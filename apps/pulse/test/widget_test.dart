import 'package:flutter_test/flutter_test.dart';
import 'package:syntropy_pulse/domain/money.dart';

void main() {
  test('placeholder keeps the default runner from expecting a counter', () {
    expect(formatNaira(0), '₦0');
  });
}
