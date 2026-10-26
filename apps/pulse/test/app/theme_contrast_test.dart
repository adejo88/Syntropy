import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:syntropy_pulse/app/theme.dart';

void main() {
  test('brand cobalt stays the button color and accents stay visible', () {
    final dark = pulseTheme().extension<PulseColors>()!;
    final light = pulseTheme(brightness: Brightness.light).extension<PulseColors>()!;

    expect(dark.brandCobalt, const Color(0xFF0069A8));
    expect(light.brandCobalt, const Color(0xFF0069A8));
    expect(dark.onBrand, const Color(0xFFFFFFFF));
    expect(light.onBrand, const Color(0xFFFFFFFF));

    expect(dark.cyan.computeLuminance(), greaterThan(0.35));
    expect(light.cyan, const Color(0xFF0069A8));
    expect(dark.foreground.computeLuminance(), greaterThan(dark.voidBlack.computeLuminance()));
    expect(light.foreground.computeLuminance(), lessThan(light.voidBlack.computeLuminance()));
    expect(light.surfaceCard.computeLuminance(), greaterThan(light.voidBlack.computeLuminance()));
  });
}
