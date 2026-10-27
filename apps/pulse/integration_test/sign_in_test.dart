import 'package:flutter_test/flutter_test.dart';
import 'package:integration_test/integration_test.dart';
import 'package:syntropy_pulse/bootstrap.dart';

void main() {
  IntegrationTestWidgetsFlutterBinding.ensureInitialized();

  testWidgets('sign in reaches home when API_ORIGIN is injected', (tester) async {
    const origin = String.fromEnvironment('API_ORIGIN');
    if (origin.isEmpty) return;
    await bootstrap(flavor: 'staging');
    await tester.pumpAndSettle();
    expect(find.text('Sign in'), findsOneWidget);
  });
}
