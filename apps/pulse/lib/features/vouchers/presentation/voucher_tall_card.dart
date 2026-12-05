import 'dart:ui' as ui;

import 'package:barcode/barcode.dart';
import 'package:flutter/material.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter/services.dart';
import 'package:syntropy_pulse/app/brand_logo.dart';
import 'package:syntropy_pulse/domain/money.dart';
import 'package:syntropy_pulse/features/operate/domain/operate_models.dart';
import 'package:syntropy_pulse/features/vouchers/domain/voucher_message.dart';

/// Formats voucher code with Crockford grouping (e.g. B7K49-MP2X5).
String formatVoucherCode(String raw) {
  final clean = raw.toUpperCase().replaceAll(RegExp('[^A-Z0-9]'), '');
  final n = clean.length;
  if (n <= 4) return clean;
  if (n == 10) return '${clean.substring(0, 5)}-${clean.substring(5)}';
  if (n % 4 == 0) {
    final parts = <String>[];
    for (var i = 0; i < clean.length; i += 4) {
      parts.add(clean.substring(i, i + 4));
    }
    return parts.join('-');
  }
  if (n % 3 == 0) {
    final parts = <String>[];
    for (var i = 0; i < clean.length; i += 3) {
      parts.add(clean.substring(i, i + 3));
    }
    return parts.join('-');
  }
  if (n.isEven) {
    final half = n ~/ 2;
    return '${clean.substring(0, half)}-${clean.substring(half)}';
  }
  return clean;
}

/// Vector QR code painter using package:barcode without external dependencies.
class QrBarcodePainter extends CustomPainter {
  const QrBarcodePainter({
    required this.data,
    this.color = Colors.black,
  });

  final String data;
  final Color color;

  @override
  void paint(Canvas canvas, Size size) {
    if (data.isEmpty) return;
    try {
      final barcode = Barcode.qrCode();
      final paint = Paint()
        ..color = color
        ..style = PaintingStyle.fill;
      for (final element in barcode.make(data, width: size.width, height: size.height)) {
        if (element is BarcodeBar && element.black) {
          canvas.drawRect(
            Rect.fromLTWH(element.left, element.top, element.width, element.height),
            paint,
          );
        }
      }
    } on Object catch (_) {
      // Graceful fallback if payload cannot be encoded
    }
  }

  @override
  bool shouldRepaint(covariant QrBarcodePainter oldDelegate) =>
      oldDelegate.data != data || oldDelegate.color != color;
}

/// Dashed divider painter for ticket separation.
class DashedLinePainter extends CustomPainter {
  const DashedLinePainter({
    this.color = const Color(0x33CBD5E1),
    this.dashWidth = 5.0,
    this.dashSpace = 4.0,
    this.strokeWidth = 1.0,
  });

  final Color color;
  final double dashWidth;
  final double dashSpace;
  final double strokeWidth;

  @override
  void paint(Canvas canvas, Size size) {
    final paint = Paint()
      ..color = color
      ..strokeWidth = strokeWidth
      ..style = PaintingStyle.stroke;

    var startX = 0.0;
    final y = size.height / 2;
    while (startX < size.width) {
      canvas.drawLine(
        Offset(startX, y),
        Offset(startX + dashWidth, y),
        paint,
      );
      startX += dashWidth + dashSpace;
    }
  }

  @override
  bool shouldRepaint(covariant DashedLinePainter oldDelegate) =>
      oldDelegate.color != color ||
      oldDelegate.dashWidth != dashWidth ||
      oldDelegate.dashSpace != dashSpace ||
      oldDelegate.strokeWidth != strokeWidth;
}

/// Captures a [RepaintBoundary] as high-resolution PNG image bytes.
Future<Uint8List> captureCardPng(GlobalKey boundaryKey, {double pixelRatio = 3.0}) async {
  final boundary = boundaryKey.currentContext?.findRenderObject() as RenderRepaintBoundary?;
  if (boundary == null) {
    throw StateError('Card render boundary is not ready for image capture');
  }
  final image = await boundary.toImage(pixelRatio: pixelRatio);
  final byteData = await image.toByteData(format: ui.ImageByteFormat.png);
  if (byteData == null) {
    throw StateError('Failed to encode card image to PNG');
  }
  return byteData.buffer.asUint8List();
}

/// A beautifully crafted 9:16 portrait digital ticket pass for sharing via
/// WhatsApp, Telegram, or camera scanning.
class VoucherTallCard extends StatelessWidget {
  const VoucherTallCard({
    required this.voucher,
    required this.planName,
    super.key,
    this.durationSec = 0,
    this.sharedUsers = 1,
    this.orgName,
    this.portalBaseUrl,
    this.slug,
    this.onCopy,
  });

  final IssuedVoucher voucher;
  final String planName;
  final int durationSec;
  final int sharedUsers;
  final String? orgName;
  final String? portalBaseUrl;
  final String? slug;
  final VoidCallback? onCopy;

  String get _portalUrl {
    final cleanCode = voucher.code.toUpperCase().replaceAll(RegExp('[^A-Z0-9]'), '');
    final base = (portalBaseUrl ?? 'https://connect.syntropy.com.ng').replaceAll(RegExp(r'/+$'), '');
    final path = (slug != null && slug!.isNotEmpty) ? '/p/$slug' : '';
    return '$base$path?code=$cleanCode';
  }

  @override
  Widget build(BuildContext context) {
    final formattedCode = formatVoucherCode(voucher.code);
    final cleanCode = voucher.code.toUpperCase().replaceAll(RegExp('[^A-Z0-9]'), '');
    final serialHint = cleanCode.length >= 6
        ? 'SN ${cleanCode.substring(0, 4)}…${cleanCode.substring(cleanCode.length - 2)}'
        : 'SN $cleanCode';
    final durationLabel = durationSec > 0 ? planLength(durationSec) : 'Active on Login';

    return Container(
      constraints: const BoxConstraints(maxWidth: 320),
      decoration: BoxDecoration(
        color: Colors.white, // Crisp white card background
        borderRadius: BorderRadius.zero,
        border: Border.all(color: const Color(0xFFE2E8F0), width: 1.5),
        boxShadow: const [
          BoxShadow(
            color: Color(0x12000000),
            blurRadius: 14,
            offset: Offset(0, 4),
          ),
        ],
      ),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          // Top Accent Bar: Syntropy Cobalt to Teal gradient
          Container(
            height: 3.5,
            decoration: const BoxDecoration(
              gradient: LinearGradient(
                colors: [
                  Color(0xFF0069A8), // Syntropy Cobalt
                  Color(0xFF00B8A9), // Syntropy Teal
                ],
              ),
            ),
          ),

          // Top Header: Brand (Left) & Price (Right)
          Padding(
            padding: const EdgeInsets.fromLTRB(18, 16, 18, 10),
            child: Row(
              mainAxisAlignment: MainAxisAlignment.spaceBetween,
              crossAxisAlignment: CrossAxisAlignment.center,
              children: [
                Expanded(
                  child: Row(
                    children: [
                      Container(
                        padding: const EdgeInsets.all(4.5),
                        decoration: const BoxDecoration(
                          color: Color(0x140069A8),
                          borderRadius: BorderRadius.zero,
                        ),
                        child: const SyntropyPulseIcon(size: 16),
                      ),
                      const SizedBox(width: 8),
                      Expanded(
                        child: Text(
                          voucherIssuerMark(orgName),
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: const TextStyle(
                            fontSize: 12,
                            fontWeight: FontWeight.w800,
                            letterSpacing: 1.4,
                            color: Color(0xFF0069A8),
                          ),
                        ),
                      ),
                    ],
                  ),
                ),
                Text(
                  formatNaira(voucher.priceKobo),
                  style: const TextStyle(
                    fontSize: 22,
                    fontWeight: FontWeight.w900,
                    color: Color(0xFF16A34A),
                  ),
                ),
              ],
            ),
          ),

          // Plan Hero Title & Metadata Chips
          Padding(
            padding: const EdgeInsets.fromLTRB(18, 0, 18, 14),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  planName.isEmpty ? 'WI-FI ACCESS' : planName.toUpperCase(),
                  style: const TextStyle(
                    fontSize: 18,
                    fontWeight: FontWeight.w900,
                    letterSpacing: 0.3,
                    color: Color(0xFF0F172A),
                  ),
                ),
                const SizedBox(height: 6),
                Wrap(
                  spacing: 6,
                  runSpacing: 4,
                  children: [
                    Container(
                      padding: const EdgeInsets.symmetric(horizontal: 7, vertical: 3),
                      decoration: BoxDecoration(
                        color: const Color(0xFFF1F5F9),
                        borderRadius: BorderRadius.zero,
                        border: Border.all(color: const Color(0xFFE2E8F0), width: 0.8),
                      ),
                      child: Row(
                        mainAxisSize: MainAxisSize.min,
                        children: [
                          const Icon(Icons.timer_outlined, size: 11.5, color: Color(0xFF64748B)),
                          const SizedBox(width: 3.5),
                          Text(
                            durationLabel,
                            style: const TextStyle(
                              fontSize: 10,
                              fontWeight: FontWeight.w600,
                              color: Color(0xFF334155),
                            ),
                          ),
                        ],
                      ),
                    ),
                    Container(
                      padding: const EdgeInsets.symmetric(horizontal: 7, vertical: 3),
                      decoration: BoxDecoration(
                        color: const Color(0xFFF1F5F9),
                        borderRadius: BorderRadius.zero,
                        border: Border.all(color: const Color(0xFFE2E8F0), width: 0.8),
                      ),
                      child: Row(
                        mainAxisSize: MainAxisSize.min,
                        children: [
                          const Icon(Icons.devices_outlined, size: 11.5, color: Color(0xFF64748B)),
                          const SizedBox(width: 3.5),
                          Text(
                            deviceCountLabel(sharedUsers),
                            style: const TextStyle(
                              fontSize: 10,
                              fontWeight: FontWeight.w600,
                              color: Color(0xFF334155),
                            ),
                          ),
                        ],
                      ),
                    ),
                  ],
                ),
              ],
            ),
          ),

          const SizedBox(height: 12),

          // Dashed Tear Separation Line (Clean, 0-radius)
          const Padding(
            padding: EdgeInsets.symmetric(horizontal: 16),
            child: CustomPaint(
              size: Size(double.infinity, 1),
              painter: DashedLinePainter(
                color: Color(0xFFCBD5E1),
                dashWidth: 5,
                dashSpace: 4,
              ),
            ),
          ),

          const SizedBox(height: 12),

          // Centerpiece: QR Code Container (Crisp White High-Contrast Box)
          Center(
            child: Container(
              width: 156,
              padding: const EdgeInsets.all(10),
              decoration: BoxDecoration(
                color: Colors.white,
                borderRadius: BorderRadius.zero,
                border: Border.all(color: const Color(0xFFE2E8F0), width: 1.2),
                boxShadow: const [
                  BoxShadow(
                    color: Color(0x0A000000),
                    blurRadius: 6,
                    offset: Offset(0, 2),
                  ),
                ],
              ),
              child: Column(
                mainAxisSize: MainAxisSize.min,
                children: [
                  CustomPaint(
                    size: const Size(136, 136),
                    painter: QrBarcodePainter(data: _portalUrl, color: Colors.black),
                  ),
                  const SizedBox(height: 6),
                  const Text(
                    'SCAN TO AUTO-CONNECT',
                    style: TextStyle(
                      fontSize: 8,
                      fontWeight: FontWeight.w800,
                      letterSpacing: 1.1,
                      color: Color(0xFF64748B),
                    ),
                  ),
                ],
              ),
            ),
          ),

          const SizedBox(height: 12),

          // Voucher Code Box (Soft brand sky tint, centered, crisp contrast)
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: 18),
            child: Material(
              color: Colors.transparent,
              child: InkWell(
                borderRadius: BorderRadius.zero,
                onTap: () {
                  Clipboard.setData(ClipboardData(text: cleanCode));
                  onCopy?.call();
                },
                child: Container(
                  width: double.infinity,
                  padding: const EdgeInsets.symmetric(vertical: 12, horizontal: 16),
                  decoration: BoxDecoration(
                    color: const Color(0xFFF0F9FF), // Syntropy sky tint
                    borderRadius: BorderRadius.zero,
                    border: Border.all(color: const Color(0xFFBAE6FD), width: 1.2),
                  ),
                  child: Column(
                    mainAxisSize: MainAxisSize.min,
                    crossAxisAlignment: CrossAxisAlignment.center,
                    children: [
                      const Text(
                        'VOUCHER CODE',
                        style: TextStyle(
                          fontSize: 9,
                          fontWeight: FontWeight.w800,
                          letterSpacing: 1.4,
                          color: Color(0xFF0069A8),
                        ),
                      ),
                      const SizedBox(height: 4),
                      FittedBox(
                        fit: BoxFit.scaleDown,
                        alignment: Alignment.center,
                        child: SelectableText(
                          formattedCode,
                          textAlign: TextAlign.center,
                          onTap: () {
                            Clipboard.setData(ClipboardData(text: cleanCode));
                            onCopy?.call();
                          },
                          style: const TextStyle(
                            fontSize: 23,
                            fontWeight: FontWeight.w900,
                            fontFamily: 'monospace',
                            letterSpacing: 2,
                            color: Color(0xFF0F172A),
                          ),
                        ),
                      ),
                    ],
                  ),
                ),
              ),
            ),
          ),

          const SizedBox(height: 4),

          // Footer / Serial
          Padding(
            padding: const EdgeInsets.fromLTRB(18, 6, 18, 14),
            child: Row(
              mainAxisAlignment: MainAxisAlignment.spaceBetween,
              children: [
                Flexible(
                  child: Text(
                    serialHint,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: const TextStyle(
                      fontSize: 9,
                      fontWeight: FontWeight.w600,
                      fontFamily: 'monospace',
                      color: Color(0xFF64748B),
                    ),
                  ),
                ),
                const SizedBox(width: 8),
                const Text(
                  'EXP 90D',
                  style: TextStyle(
                    fontSize: 8.5,
                    fontWeight: FontWeight.w700,
                    letterSpacing: 0.6,
                    color: Color(0xFF64748B),
                  ),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}
