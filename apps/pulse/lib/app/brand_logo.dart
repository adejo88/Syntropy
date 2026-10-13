import 'package:flutter/material.dart';

enum BrandLogoVariant {
  auto,
  colour,
  dark,
  white,
}

/// Official Syntropy Pulse brand icon mark widget.
class SyntropyPulseIcon extends StatelessWidget {
  const SyntropyPulseIcon({
    super.key,
    this.size = 32,
    this.variant = BrandLogoVariant.auto,
    this.fit = BoxFit.contain,
  });

  final double size;
  final BrandLogoVariant variant;
  final BoxFit fit;

  @override
  Widget build(BuildContext context) {
    final isDark = Theme.of(context).brightness == Brightness.dark;
    final String assetPath;

    switch (variant) {
      case BrandLogoVariant.white:
        assetPath = 'assets/brand/syntropy_icon_white.png';
      case BrandLogoVariant.dark:
        assetPath = 'assets/brand/syntropy_icon_dark.png';
      case BrandLogoVariant.colour:
        assetPath = 'assets/brand/syntropy_icon.png';
      case BrandLogoVariant.auto:
        assetPath = isDark
            ? 'assets/brand/syntropy_icon_dark.png'
            : 'assets/brand/syntropy_icon.png';
    }

    return Image.asset(
      assetPath,
      width: size,
      height: size,
      fit: fit,
      semanticLabel: 'Syntropy Icon',
    );
  }
}

/// Official Syntropy Pulse full horizontal logo widget.
class SyntropyPulseLogo extends StatelessWidget {
  const SyntropyPulseLogo({
    super.key,
    this.height = 36,
    this.variant = BrandLogoVariant.auto,
    this.fit = BoxFit.contain,
  });

  final double height;
  final BrandLogoVariant variant;
  final BoxFit fit;

  @override
  Widget build(BuildContext context) {
    final isDark = Theme.of(context).brightness == Brightness.dark;
    final String assetPath;

    switch (variant) {
      case BrandLogoVariant.white:
        assetPath = 'assets/brand/syntropy_logo_white.png';
      case BrandLogoVariant.dark:
        assetPath = 'assets/brand/syntropy_logo_dark.png';
      case BrandLogoVariant.colour:
        assetPath = 'assets/brand/syntropy_logo.png';
      case BrandLogoVariant.auto:
        assetPath = isDark
            ? 'assets/brand/syntropy_logo_dark.png'
            : 'assets/brand/syntropy_logo.png';
    }

    // 1390 / 465 ≈ 2.989 aspect ratio
    final width = height * 2.989;

    return Image.asset(
      assetPath,
      width: width,
      height: height,
      fit: fit,
      semanticLabel: 'Syntropy WiFi and Hotspot',
    );
  }
}
