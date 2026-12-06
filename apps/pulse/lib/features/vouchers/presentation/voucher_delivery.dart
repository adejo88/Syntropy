import 'dart:io';

import 'package:flutter/services.dart';
import 'package:path_provider/path_provider.dart';
import 'package:pdf/pdf.dart';
import 'package:pdf/widgets.dart' as pw;
import 'package:printing/printing.dart';
import 'package:share_plus/share_plus.dart';
import 'package:syntropy_pulse/features/operate/domain/operate_models.dart';
import 'package:syntropy_pulse/features/vouchers/domain/voucher_message.dart';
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

Future<void> shareVoucherImage(Uint8List bytes, {String? text}) async {
  final file = await writeVoucherXFile(
    bytes,
    fileName: 'syntropy-voucher.png',
    mimeType: 'image/png',
  );
  await shareVoucherFiles([file], text: text, title: 'Voucher card');
}

/// Writes voucher bytes to a named file. WhatsApp treats an unnamed buffer as
/// a document or as text, so the share sheet must receive a `.png` or `.pdf`.
Future<XFile> writeVoucherXFile(
  Uint8List bytes, {
  required String fileName,
  required String mimeType,
  Directory? directory,
}) async {
  final dir = directory ?? await getTemporaryDirectory();
  final safeName = fileName.replaceAll(RegExp('[^A-Za-z0-9._-]'), '-');
  final file = File('${dir.path}/$safeName');
  await file.writeAsBytes(bytes, flush: true);
  return XFile(file.path, mimeType: mimeType, name: safeName);
}

/// Opens the system share sheet. Save to Files and Downloads live on that sheet.
Future<void> shareVoucherFiles(
  List<XFile> files, {
  String? text,
  String? title,
}) async {
  final caption = text?.trim();
  await SharePlus.instance.share(
    ShareParams(
      files: files,
      text: (caption == null || caption.isEmpty) ? null : caption,
      title: title,
      downloadFallbackEnabled: true,
      fileNameOverrides: [for (final file in files) file.name],
    ),
  );
}

Future<void> copyVoucherText(String text) {
  return Clipboard.setData(ClipboardData(text: text));
}

/// Formats currency safely for standard PDF Helvetica without unicode missing glyphs.
String formatPdfPrice(int kobo) {
  if (kobo <= 0) return 'Free';
  final amount = (kobo / 100).toStringAsFixed(kobo % 100 == 0 ? 0 : 2);
  return 'NGN $amount';
}

/// Formats voucher serial number hint using pure ASCII (e.g. SN 7K49..X5)
/// to avoid Helvetica/Courier missing unicode glyph warnings.
String formatPdfSerial(String code) {
  final clean = code.toUpperCase().replaceAll(RegExp('[^A-Z0-9]'), '');
  if (clean.length >= 6) {
    return 'SN ${clean.substring(0, 4)}..${clean.substring(clean.length - 2)}';
  }
  return 'SN $clean';
}

/// Formats voucher expiry into a compact badge matching the web app.
String formatPdfExpiry(String? raw) {
  if (raw == null || raw.trim().isEmpty) return 'Exp 90d';
  final trimmed = raw.trim();
  final daysMatch = RegExp(
    r'^(\d+)\s*days?',
    caseSensitive: false,
  ).firstMatch(trimmed);
  if (daysMatch != null) return 'Exp ${daysMatch.group(1)}d';
  final hoursMatch = RegExp(
    r'^(\d+)\s*hours?',
    caseSensitive: false,
  ).firstMatch(trimmed);
  if (hoursMatch != null) return 'Exp ${hoursMatch.group(1)}h';
  if (trimmed.length <= 10) return 'Exp $trimmed';
  return 'Exp 90d';
}

/// Builds a PDF Document with exact template parity matching Next.js `apps/web/src/lib/voucher-print.ts`:
/// - A4 Compact 24 (`a4-compact-24`): 3 columns x 8 rows = 24 vouchers per sheet with dashed cutting borders.
/// - Thermal Roll 58 Eco (`roll-58-eco`): 54mm printable continuous roll with tear dividers.
pw.Document buildVouchersDocument(
  VoucherIssue issue, {
  bool thermal = false,
  String portalBaseUrl = 'https://connect.syntropy.com.ng',
  String? slug,
  String? orgName,
}) {
  final doc = pw.Document();
  final issuer = voucherIssuerMark(orgName);
  final base = portalBaseUrl.replaceAll(RegExp(r'/+$'), '');
  final path = (slug != null && slug.isNotEmpty) ? '/p/$slug' : '';

  if (thermal) {
    // Thermal Roll 58 Eco (matches .card-roll-58-eco in Next.js voucher-print.ts)
    final rollHeight =
        (issue.vouchers.isEmpty ? 50 : issue.vouchers.length * 42.0 + 10) *
        PdfPageFormat.mm;
    doc.addPage(
      pw.Page(
        pageFormat: PdfPageFormat(
          58 * PdfPageFormat.mm,
          rollHeight,
          marginAll: 2 * PdfPageFormat.mm,
        ),
        build: (context) => pw.Column(
          crossAxisAlignment: pw.CrossAxisAlignment.stretch,
          children: [
            for (final voucher in issue.vouchers) ...[
              pw.Container(
                padding: const pw.EdgeInsets.symmetric(
                  vertical: 2.5 * PdfPageFormat.mm,
                  horizontal: 1 * PdfPageFormat.mm,
                ),
                child: pw.Row(
                  crossAxisAlignment: pw.CrossAxisAlignment.center,
                  children: [
                    pw.Column(
                      mainAxisSize: pw.MainAxisSize.min,
                      children: [
                        pw.BarcodeWidget(
                          barcode: pw.Barcode.qrCode(),
                          data:
                              '$base$path?code=${voucher.code.toUpperCase().replaceAll(RegExp('[^A-Z0-9]'), '')}',
                          width: 18 * PdfPageFormat.mm,
                          height: 18 * PdfPageFormat.mm,
                        ),
                        pw.SizedBox(height: 1),
                        pw.Text(
                          'SCAN',
                          style: pw.TextStyle(
                            fontSize: 4.8,
                            fontWeight: pw.FontWeight.bold,
                            color: PdfColor.fromHex('#64748b'),
                          ),
                        ),
                      ],
                    ),
                    pw.SizedBox(width: 2.2 * PdfPageFormat.mm),
                    pw.Expanded(
                      child: pw.Column(
                        crossAxisAlignment: pw.CrossAxisAlignment.start,
                        children: [
                          pw.Row(
                            mainAxisAlignment:
                                pw.MainAxisAlignment.spaceBetween,
                            children: [
                              pw.Text(
                                issuer,
                                style: pw.TextStyle(
                                  fontSize: 6.8,
                                  fontWeight: pw.FontWeight.bold,
                                  color: PdfColors.black,
                                ),
                              ),
                              pw.Text(
                                formatPdfPrice(voucher.priceKobo),
                                style: pw.TextStyle(
                                  fontSize: 7.2,
                                  fontWeight: pw.FontWeight.bold,
                                  color: PdfColors.black,
                                ),
                              ),
                            ],
                          ),
                          pw.SizedBox(height: 0.6 * PdfPageFormat.mm),
                          pw.Text(
                            issue.planName.isEmpty
                                ? 'Wi-Fi Access'
                                : issue.planName,
                            maxLines: 1,
                            style: const pw.TextStyle(
                              fontSize: 6.2,
                              color: PdfColors.grey800,
                            ),
                          ),
                          pw.SizedBox(height: 1 * PdfPageFormat.mm),
                          pw.Text(
                            formatVoucherCode(voucher.code),
                            style: pw.TextStyle(
                              font: pw.Font.courierBold(),
                              fontSize: 10,
                              fontWeight: pw.FontWeight.bold,
                              letterSpacing: 0.5,
                              color: PdfColors.black,
                            ),
                          ),
                          pw.SizedBox(height: 0.8 * PdfPageFormat.mm),
                          pw.Text(
                            voucherGuestFootnote(
                              sharedUsers: issue.sharedUsers,
                              maxRedemptions: issue.maxRedemptions,
                            ),
                            style: const pw.TextStyle(
                              fontSize: 5.5,
                              color: PdfColors.grey700,
                            ),
                          ),
                          pw.SizedBox(height: 0.8 * PdfPageFormat.mm),
                          pw.Row(
                            mainAxisAlignment:
                                pw.MainAxisAlignment.spaceBetween,
                            children: [
                              pw.Text(
                                formatPdfSerial(voucher.code),
                                style: pw.TextStyle(
                                  font: pw.Font.courier(),
                                  fontSize: 5,
                                  color: PdfColor.fromHex('#94a3b8'),
                                ),
                              ),
                              pw.Text(
                                'Exp 90d',
                                style: pw.TextStyle(
                                  fontSize: 5,
                                  fontWeight: pw.FontWeight.bold,
                                  color: PdfColor.fromHex('#64748b'),
                                ),
                              ),
                            ],
                          ),
                        ],
                      ),
                    ),
                  ],
                ),
              ),
              pw.Center(
                child: pw.Text(
                  '- - - - - - - - - - - - - - - - - - - - - - - - - - - - - - -',
                  style: const pw.TextStyle(
                    fontSize: 5,
                    color: PdfColors.grey400,
                  ),
                ),
              ),
              pw.SizedBox(height: 2 * PdfPageFormat.mm),
            ],
          ],
        ),
      ),
    );
  } else {
    // A4 Compact 24 Grid (exact match with Next.js voucher-print.ts: .grid-a4-compact-24)
    // 3 columns x 8 rows = 24 vouchers per sheet, 6mm margins, 0.5pt dashed cutting lines
    const pageSize = 24;
    final totalVouchers = issue.vouchers.length;
    final pageCount = totalVouchers == 0
        ? 1
        : (totalVouchers / pageSize).ceil();

    for (var p = 0; p < pageCount; p++) {
      final startIndex = p * pageSize;
      final endIndex = (startIndex + pageSize < totalVouchers)
          ? startIndex + pageSize
          : totalVouchers;
      final pageVouchers = issue.vouchers.sublist(startIndex, endIndex);

      doc.addPage(
        pw.Page(
          pageFormat: PdfPageFormat.a4,
          margin: const pw.EdgeInsets.all(6 * PdfPageFormat.mm),
          build: (context) {
            return pw.Table(
              border: pw.TableBorder.all(
                color: PdfColor.fromHex('#cbd5e1'),
                width: 0.5,
                style: pw.BorderStyle.dashed,
              ),
              columnWidths: const {
                0: pw.FlexColumnWidth(1),
                1: pw.FlexColumnWidth(1),
                2: pw.FlexColumnWidth(1),
              },
              children: [
                for (var row = 0; row < 8; row++)
                  pw.TableRow(
                    children: [
                      for (var col = 0; col < 3; col++)
                        () {
                          final idx = (row * 3) + col;
                          if (idx < pageVouchers.length) {
                            final voucher = pageVouchers[idx];
                            return _buildA4CompactCell(
                              voucher: voucher,
                              planName: issue.planName,
                              sharedUsers: issue.sharedUsers,
                              maxRedemptions: issue.maxRedemptions,
                              issuer: issuer,
                              qrPayload:
                                  '$base$path?code=${voucher.code.toUpperCase().replaceAll(RegExp('[^A-Z0-9]'), '')}',
                            );
                          }
                          // Empty cell with exact 35mm height to maintain 3x8 cutting grid
                          return pw.Container(height: 35 * PdfPageFormat.mm);
                        }(),
                    ],
                  ),
              ],
            );
          },
        ),
      );
    }
  }

  return doc;
}

/// Renders a single A4 compact-24 voucher card cell (matches .card-compact-24).
pw.Widget _buildA4CompactCell({
  required IssuedVoucher voucher,
  required String planName,
  required int sharedUsers,
  required int maxRedemptions,
  required String qrPayload,
  required String issuer,
}) {
  return pw.Container(
    height: 35 * PdfPageFormat.mm,
    padding: const pw.EdgeInsets.symmetric(
      horizontal: 2.8 * PdfPageFormat.mm,
      vertical: 2.2 * PdfPageFormat.mm,
    ),
    child: pw.Column(
      crossAxisAlignment: pw.CrossAxisAlignment.stretch,
      mainAxisAlignment: pw.MainAxisAlignment.spaceBetween,
      children: [
        // Header: Brand (teal), Plan (center, grey), Price (bold)
        pw.Row(
          mainAxisAlignment: pw.MainAxisAlignment.spaceBetween,
          crossAxisAlignment: pw.CrossAxisAlignment.center,
          children: [
            pw.Text(
              issuer,
              style: pw.TextStyle(
                fontSize: 7.5,
                fontWeight: pw.FontWeight.bold,
                color: PdfColor.fromHex('#0f766e'),
                letterSpacing: 0.5,
              ),
            ),
            pw.Expanded(
              child: pw.Text(
                planName.isEmpty ? 'Wi-Fi' : planName,
                textAlign: pw.TextAlign.center,
                maxLines: 1,
                style: pw.TextStyle(
                  fontSize: 7,
                  fontWeight: pw.FontWeight.bold,
                  color: PdfColor.fromHex('#334155'),
                ),
              ),
            ),
            pw.Text(
              formatPdfPrice(voucher.priceKobo),
              style: pw.TextStyle(
                fontSize: 8,
                fontWeight: pw.FontWeight.bold,
                color: PdfColor.fromHex('#09090b'),
              ),
            ),
          ],
        ),
        // Body: Split Left QR, Right Details
        pw.Row(
          crossAxisAlignment: pw.CrossAxisAlignment.center,
          children: [
            // Left QR Column
            pw.Column(
              mainAxisSize: pw.MainAxisSize.min,
              children: [
                pw.BarcodeWidget(
                  barcode: pw.Barcode.qrCode(),
                  data: qrPayload,
                  width: 19 * PdfPageFormat.mm,
                  height: 19 * PdfPageFormat.mm,
                ),
                pw.SizedBox(height: 0.8),
                pw.Text(
                  'SCAN TO GO',
                  style: pw.TextStyle(
                    fontSize: 4.8,
                    fontWeight: pw.FontWeight.bold,
                    letterSpacing: 0.3,
                    color: PdfColor.fromHex('#64748b'),
                  ),
                ),
              ],
            ),
            pw.SizedBox(width: 2.2 * PdfPageFormat.mm),
            // Right Data Column
            pw.Expanded(
              child: pw.Column(
                crossAxisAlignment: pw.CrossAxisAlignment.start,
                mainAxisAlignment: pw.MainAxisAlignment.center,
                children: [
                  pw.Text(
                    formatVoucherCode(voucher.code),
                    style: pw.TextStyle(
                      font: pw.Font.courierBold(),
                      fontSize: 10.5,
                      fontWeight: pw.FontWeight.bold,
                      letterSpacing: 0.6,
                      color: PdfColor.fromHex('#09090b'),
                    ),
                  ),
                  pw.SizedBox(height: 1.2 * PdfPageFormat.mm),
                  pw.Text(
                    '${planName.isNotEmpty ? planName : "Wi-Fi"} · ${voucherGuestFootnote(sharedUsers: sharedUsers, maxRedemptions: maxRedemptions)}',
                    maxLines: 1,
                    style: pw.TextStyle(
                      fontSize: 5.5,
                      fontWeight: pw.FontWeight.bold,
                      color: PdfColor.fromHex('#334155'),
                    ),
                  ),
                  pw.SizedBox(height: 1 * PdfPageFormat.mm),
                  pw.Row(
                    mainAxisAlignment: pw.MainAxisAlignment.spaceBetween,
                    children: [
                      pw.Text(
                        formatPdfSerial(voucher.code),
                        style: pw.TextStyle(
                          font: pw.Font.courier(),
                          fontSize: 4.8,
                          color: PdfColor.fromHex('#94a3b8'),
                        ),
                      ),
                      pw.Text(
                        'Exp 90d',
                        style: pw.TextStyle(
                          fontSize: 4.8,
                          fontWeight: pw.FontWeight.bold,
                          color: PdfColor.fromHex('#64748b'),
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

/// Shares the voucher PDF. The system sheet can send it or save it to Files.
/// Thermal and A4 keep the same layouts. This does not open a print dialog.
Future<void> shareVoucherPdf(
  VoucherIssue issue, {
  bool thermal = false,
  String portalBaseUrl = 'https://connect.syntropy.com.ng',
  String? slug,
  String? orgName,
  String? text,
}) async {
  final doc = buildVouchersDocument(
    issue,
    thermal: thermal,
    portalBaseUrl: portalBaseUrl,
    slug: slug,
    orgName: orgName,
  );
  final bytes = await doc.save();
  final file = await writeVoucherXFile(
    bytes,
    fileName: thermal
        ? 'syntropy-vouchers-thermal.pdf'
        : 'syntropy-vouchers-a4.pdf',
    mimeType: 'application/pdf',
  );
  await shareVoucherFiles([file], text: text, title: 'Voucher PDF');
}

/// Renders the voucher sheet to PNG pages and shares those images.
/// A batch has no on-screen card, so WhatsApp still receives an image.
Future<void> shareVoucherSheetImages(
  VoucherIssue issue, {
  bool thermal = false,
  String portalBaseUrl = 'https://connect.syntropy.com.ng',
  String? slug,
  String? orgName,
  String? text,
}) async {
  final doc = buildVouchersDocument(
    issue,
    thermal: thermal,
    portalBaseUrl: portalBaseUrl,
    slug: slug,
    orgName: orgName,
  );
  final pdf = await doc.save();
  final pngs = <Uint8List>[];
  await for (final page in Printing.raster(pdf, dpi: 144)) {
    pngs.add(await page.toPng());
  }
  if (pngs.isEmpty) {
    throw StateError('Could not make a voucher image');
  }
  final files = <XFile>[];
  for (var i = 0; i < pngs.length; i++) {
    files.add(
      await writeVoucherXFile(
        pngs[i],
        fileName: 'syntropy-voucher-${i + 1}.png',
        mimeType: 'image/png',
      ),
    );
  }
  await shareVoucherFiles(files, text: text, title: 'Voucher card');
}
