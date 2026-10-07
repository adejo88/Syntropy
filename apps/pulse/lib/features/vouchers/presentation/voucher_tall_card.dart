import 'dart:ui' as ui;

import 'package:barcode/barcode.dart';
import 'package:flutter/material.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter/services.dart';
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
        if (element is BarcodeBar) {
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
    this.portalBaseUrl,
    this.slug,
    this.onCopy,
  });

  final IssuedVoucher voucher;
  final String planName;
  final int durationSec;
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
        gradient: const LinearGradient(
          begin: Alignment.topLeft,
          end: Alignment.bottomRight,
          colors: [
            Color(0xFF0F172A), // Deep slate blue
            Color(0xFF020617), // Near black
          ],
        ),
        borderRadius: BorderRadius.circular(22),
        border: Border.all(color: const Color(0x4000F0FF), width: 1.2),
        boxShadow: const [
          BoxShadow(
            color: Color(0x3300F0FF),
            blurRadius: 18,
            offset: Offset(0, 6),
          ),
          BoxShadow(
            color: Color(0x66000000),
            blurRadius: 24,
            offset: Offset(0, 10),
          ),
        ],
      ),
      child: ClipRRect(
        borderRadius: BorderRadius.circular(22),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            // Top Accent Bar
            Container(
              height: 4,
              decoration: const BoxDecoration(
                gradient: LinearGradient(
                  colors: [
                    Color(0xFF00F0FF), // Neon cyan
                    Color(0xFF10B981), // Emerald mint
                  ],
                ),
              ),
            ),

            // Top Header: Brand + Badge
            Padding(
              padding: const EdgeInsets.fromLTRB(16, 16, 16, 12),
              child: Wrap(
                alignment: WrapAlignment.spaceBetween,
                crossAxisAlignment: WrapCrossAlignment.center,
                spacing: 8,
                runSpacing: 4,
                children: [
                  Row(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      Container(
                        padding: const EdgeInsets.all(4),
                        decoration: BoxDecoration(
                          color: const Color(0x2000F0FF),
                          borderRadius: BorderRadius.circular(6),
                        ),
                        child: const Icon(
                          Icons.wifi_tethering,
                          size: 14,
                          color: Color(0xFF00F0FF),
                        ),
                      ),
                      const SizedBox(width: 6),
                      const Text(
                        'SYNTROPY',
                        style: TextStyle(
                          fontSize: 11,
                          fontWeight: FontWeight.w800,
                          letterSpacing: 1.2,
                          color: Color(0xFF00F0FF),
                        ),
                      ),
                    ],
                  ),
                  Container(
                    padding: const EdgeInsets.symmetric(horizontal: 7, vertical: 2.5),
                    decoration: BoxDecoration(
                      color: const Color(0x1A10B981),
                      borderRadius: BorderRadius.circular(999),
                      border: Border.all(color: const Color(0x4D10B981)),
                    ),
                    child: const Text(
                      'SECURE PASS',
                      style: TextStyle(
                        fontSize: 8,
                        fontWeight: FontWeight.w700,
                        letterSpacing: 0.6,
                        color: Color(0xFF10B981),
                      ),
                    ),
                  ),
                ],
              ),
            ),

            // Plan Hero & Price
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: 20),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    planName.isEmpty ? 'WI-FI ACCESS' : planName.toUpperCase(),
                    style: const TextStyle(
                      fontSize: 19,
                      fontWeight: FontWeight.w900,
                      letterSpacing: 0.5,
                      color: Colors.white,
                    ),
                  ),
                  const SizedBox(height: 4),
                  Wrap(
                    alignment: WrapAlignment.spaceBetween,
                    crossAxisAlignment: WrapCrossAlignment.center,
                    spacing: 8,
                    runSpacing: 6,
                    children: [
                      Text(
                        formatNaira(voucher.priceKobo),
                        style: const TextStyle(
                          fontSize: 22,
                          fontWeight: FontWeight.w900,
                          color: Color(0xFF10B981),
                        ),
                      ),
                      Wrap(
                        spacing: 6,
                        runSpacing: 4,
                        children: [
                          Container(
                            padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 2),
                            decoration: BoxDecoration(
                              color: const Color(0x1FFFFFFF),
                              borderRadius: BorderRadius.circular(6),
                            ),
                            child: Row(
                              mainAxisSize: MainAxisSize.min,
                              children: [
                                const Icon(Icons.timer_outlined, size: 11, color: Color(0xFF94A3B8)),
                                const SizedBox(width: 3),
                                Text(
                                  durationLabel,
                                  style: const TextStyle(
                                    fontSize: 9.5,
                                    fontWeight: FontWeight.w600,
                                    color: Color(0xFFE2E8F0),
                                  ),
                                ),
                              ],
                            ),
                          ),
                          Container(
                            padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 2),
                            decoration: BoxDecoration(
                              color: const Color(0x1FFFFFFF),
                              borderRadius: BorderRadius.circular(6),
                            ),
                            child: const Text(
                              '1 Device',
                              style: TextStyle(
                                fontSize: 9.5,
                                fontWeight: FontWeight.w600,
                                color: Color(0xFFE2E8F0),
                              ),
                            ),
                          ),
                        ],
                      ),
                    ],
                  ),
                ],
              ),
            ),

            const SizedBox(height: 10),

            // Ticket Notch & Dashed Tear Divider
            SizedBox(
              height: 18,
              child: Stack(
                alignment: Alignment.center,
                children: [
                  const CustomPaint(
                    size: Size(double.infinity, 1),
                    painter: DashedLinePainter(
                      color: Color(0x4064748B),
                      dashWidth: 6,
                      dashSpace: 5,
                    ),
                  ),
                  Positioned(
                    left: -10,
                    child: Container(
                      width: 20,
                      height: 20,
                      decoration: const BoxDecoration(
                        color: Color(0xFF090D16),
                        shape: BoxShape.circle,
                      ),
                    ),
                  ),
                  Positioned(
                    right: -10,
                    child: Container(
                      width: 20,
                      height: 20,
                      decoration: const BoxDecoration(
                        color: Color(0xFF090D16),
                        shape: BoxShape.circle,
                      ),
                    ),
                  ),
                ],
              ),
            ),

            const SizedBox(height: 8),

            // Centerpiece: QR Code Box
            Center(
              child: Container(
                width: 156,
                padding: const EdgeInsets.all(10),
                decoration: BoxDecoration(
                  color: Colors.white,
                  borderRadius: BorderRadius.circular(14),
                  boxShadow: const [
                    BoxShadow(
                      color: Color(0x1A000000),
                      blurRadius: 10,
                      offset: Offset(0, 4),
                    ),
                  ],
                ),
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    CustomPaint(
                      size: const Size(136, 136),
                      painter: QrBarcodePainter(data: _portalUrl),
                    ),
                    const SizedBox(height: 5),
                    const Text(
                      'SCAN TO AUTO-CONNECT',
                      style: TextStyle(
                        fontSize: 8,
                        fontWeight: FontWeight.w800,
                        letterSpacing: 1.1,
                        color: Color(0xFF475569),
                      ),
                    ),
                  ],
                ),
              ),
            ),

            const SizedBox(height: 10),

            // Voucher Code Box
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: 20),
              child: Container(
                padding: const EdgeInsets.symmetric(vertical: 10, horizontal: 14),
                decoration: BoxDecoration(
                  color: const Color(0xFF050914),
                  borderRadius: BorderRadius.circular(12),
                  border: Border.all(color: const Color(0x4D00F0FF)),
                ),
                child: Row(
                  children: [
                    Expanded(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          const Text(
                            'VOUCHER CODE',
                            style: TextStyle(
                              fontSize: 8.5,
                              fontWeight: FontWeight.w700,
                              letterSpacing: 1,
                              color: Color(0xFF00F0FF),
                            ),
                          ),
                          const SizedBox(height: 2),
                          FittedBox(
                            fit: BoxFit.scaleDown,
                            alignment: Alignment.centerLeft,
                            child: SelectableText(
                              formattedCode,
                              style: const TextStyle(
                                fontSize: 21,
                                fontWeight: FontWeight.w900,
                                fontFamily: 'monospace',
                                letterSpacing: 1.8,
                                color: Colors.white,
                              ),
                            ),
                          ),
                        ],
                      ),
                    ),
                    IconButton(
                      icon: const Icon(Icons.copy, size: 18, color: Color(0xFF00F0FF)),
                      tooltip: 'Copy voucher code',
                      onPressed: () {
                        Clipboard.setData(ClipboardData(text: cleanCode));
                        onCopy?.call();
                      },
                    ),
                  ],
                ),
              ),
            ),

            const SizedBox(height: 10),

            // How to Connect Guide
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: 20),
              child: Container(
                padding: const EdgeInsets.all(8),
                decoration: BoxDecoration(
                  color: const Color(0x0FFFFFFF),
                  borderRadius: BorderRadius.circular(10),
                ),
                child: const Column(
                  children: [
                    _StepRow(number: '1', text: 'Connect device to Wi-Fi SSID'),
                    SizedBox(height: 3),
                    _StepRow(number: '2', text: 'Scan QR or enter code at portal'),
                    SizedBox(height: 3),
                    _StepRow(number: '3', text: 'Instant high-speed internet'),
                  ],
                ),
              ),
            ),

            // Footer / Serial
            Padding(
              padding: const EdgeInsets.fromLTRB(20, 8, 20, 12),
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
      ),
    );
  }
}

class _StepRow extends StatelessWidget {
  const _StepRow({required this.number, required this.text});

  final String number;
  final String text;

  @override
  Widget build(BuildContext context) {
    return Row(
      children: [
        Container(
          width: 14,
          height: 14,
          alignment: Alignment.center,
          decoration: const BoxDecoration(
            color: Color(0x3300F0FF),
            shape: BoxShape.circle,
          ),
          child: Text(
            number,
            style: const TextStyle(
              fontSize: 8.5,
              fontWeight: FontWeight.w800,
              color: Color(0xFF00F0FF),
            ),
          ),
        ),
        const SizedBox(width: 8),
        Expanded(
          child: Text(
            text,
            style: const TextStyle(
              fontSize: 10,
              fontWeight: FontWeight.w500,
              color: Color(0xFFCBD5E1),
            ),
          ),
        ),
      ],
    );
  }
}
