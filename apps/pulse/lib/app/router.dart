import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:syntropy_pulse/app/providers.dart';
import 'package:syntropy_pulse/features/expenses/presentation/expenses_page.dart';
import 'package:syntropy_pulse/features/expenses/presentation/log_expense_page.dart';
import 'package:syntropy_pulse/features/finance/presentation/finance_page.dart';
import 'package:syntropy_pulse/features/operate/domain/operate_models.dart';
import 'package:syntropy_pulse/features/operate/presentation/operate_pages.dart';
import 'package:syntropy_pulse/features/packages/presentation/create_package_page.dart';
import 'package:syntropy_pulse/features/session/application/session_controller.dart';
import 'package:syntropy_pulse/features/session/application/session_state.dart';
import 'package:syntropy_pulse/features/session/presentation/sign_in_page.dart';
import 'package:syntropy_pulse/features/vouchers/presentation/voucher_pages.dart';

final routerRefreshProvider = Provider<ValueNotifier<int>>((ref) {
  final tick = ValueNotifier<int>(0);
  ref.listen(sessionProvider, (_, _) => tick.value++);
  ref.listen(unlockedProvider, (_, _) => tick.value++);
  ref.listen(biometricEnabledProvider, (_, _) => tick.value++);
  ref.onDispose(tick.dispose);
  return tick;
});

final routerProvider = Provider<GoRouter>((ref) {
  final refresh = ref.watch(routerRefreshProvider);
  return GoRouter(
    initialLocation: '/sessions',
    refreshListenable: refresh,
    redirect: (context, state) {
      final auth = ref.read(sessionProvider);
      final loc = state.matchedLocation;
      final uri = state.uri;
      if (uri.host == 'sites' && uri.pathSegments.isNotEmpty) {
        return '/sites/${uri.pathSegments.first}';
      }
      if (auth is AuthRestoring) return loc == '/splash' ? null : '/splash';
      if (auth is AuthRejected) return loc == '/rejected' ? null : '/rejected';
      if (auth is AuthSignedOut) {
        if (loc != '/sign-in' &&
            loc != '/splash' &&
            loc != '/unlock' &&
            loc != '/reconnect') {
          ref.read(pendingLocationProvider.notifier).text = state.uri.path;
        }
        return loc == '/sign-in' ? null : '/sign-in';
      }
      if (auth is AuthLocked) return loc == '/unlock' ? null : '/unlock';
      final locked =
          ref.read(biometricEnabledProvider) && !ref.read(unlockedProvider);
      if (locked) {
        if (loc != '/unlock' &&
            loc != '/sign-in' &&
            loc != '/splash' &&
            loc != '/reconnect') {
          ref.read(pendingLocationProvider.notifier).text = state.uri.path;
        }
        return loc == '/unlock' ? null : '/unlock';
      }
      if (auth is AuthOffline) return loc == '/reconnect' ? null : '/reconnect';
      if (loc == '/sign-in' ||
          loc == '/splash' ||
          loc == '/rejected' ||
          loc == '/unlock' ||
          loc == '/reconnect') {
        final pending = ref.read(pendingLocationProvider);
        ref.read(pendingLocationProvider.notifier).text = null;
        return pending ?? '/home';
      }
      return null;
    },
    routes: [
      GoRoute(path: '/splash', builder: (_, _) => const SplashPage()),
      GoRoute(path: '/sign-in', builder: (_, _) => const SignInPage()),
      GoRoute(path: '/rejected', builder: (_, _) => const RejectedPage()),
      GoRoute(path: '/unlock', builder: (_, _) => const UnlockPage()),
      GoRoute(path: '/reconnect', builder: (_, _) => const ReconnectPage()),
      StatefulShellRoute.indexedStack(
        builder: (_, _, shell) => PulseShell(shell: shell),
        branches: [
          StatefulShellBranch(
            routes: [
              GoRoute(path: '/home', builder: (_, _) => const HomePage()),
            ],
          ),
          StatefulShellBranch(
            routes: [
              GoRoute(
                path: '/sites',
                builder: (_, _) => const SitesPage(),
                routes: [
                  GoRoute(
                    path: ':siteId',
                    builder: (_, state) =>
                        SitePage(siteId: state.pathParameters['siteId']!),
                  ),
                ],
              ),
            ],
          ),
          StatefulShellBranch(
            observers: [sessionListObserver],
            routes: [
              GoRoute(
                path: '/sessions',
                builder: (_, state) =>
                    SessionsPage(siteId: state.uri.queryParameters['site']),
                routes: [
                  GoRoute(
                    path: ':entitlementId',
                    builder: (_, state) => SessionDetailPage(
                      entitlementId: state.pathParameters['entitlementId']!,
                      initial: state.extra is SessionRecord
                          ? state.extra! as SessionRecord
                          : null,
                    ),
                  ),
                ],
              ),
            ],
          ),
          StatefulShellBranch(
            routes: [
              GoRoute(
                path: '/customers',
                builder: (_, _) => const CustomersPage(),
                routes: [
                  GoRoute(
                    path: ':customerId',
                    builder: (_, state) => CustomerPage(
                      customerId: state.pathParameters['customerId']!,
                      phone: state.uri.queryParameters['phone'] ?? '',
                    ),
                  ),
                ],
              ),
            ],
          ),
        ],
      ),
      GoRoute(path: '/payments', builder: (_, _) => const PaymentsPage()),
      GoRoute(path: '/expenses', builder: (_, _) => const ExpensesPage()),
      GoRoute(
        path: '/expenses/create',
        builder: (_, _) => const LogExpensePage(),
      ),
      GoRoute(path: '/finance', builder: (_, _) => const FinancePage()),
      GoRoute(
        path: '/packages/create',
        builder: (_, _) => const CreatePackagePage(),
      ),
      GoRoute(path: '/vouchers', builder: (_, _) => const VouchersPage()),
      GoRoute(
        path: '/vouchers/issued',
        builder: (_, state) {
          final extra = state.extra;
          if (extra is! VoucherIssue) {
            return const VoucherIssuedPage(
              issue: VoucherIssue(
                batchId: 'demo-batch',
                planName: 'Day Pass (5 GB)',
                phone: '08031234567',
                vouchers: [
                  IssuedVoucher(id: 'v1', code: '8THJJET9EW', priceKobo: 40000),
                ],
              ),
            );
          }
          return VoucherIssuedPage(issue: extra);
        },
      ),
      GoRoute(path: '/account', builder: (_, _) => const AccountPage()),
    ],
  );
});
