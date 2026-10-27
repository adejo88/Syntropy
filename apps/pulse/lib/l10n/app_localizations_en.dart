// ignore: unused_import
import 'package:intl/intl.dart' as intl;
import 'app_localizations.dart';

// ignore_for_file: type=lint

/// The translations for English (`en`).
class AppLocalizationsEn extends AppLocalizations {
  AppLocalizationsEn([String locale = 'en']) : super(locale);

  @override
  String get appTitle => 'Syntropy Pulse';

  @override
  String get signIn => 'Sign in';

  @override
  String get email => 'Email';

  @override
  String get password => 'Password';

  @override
  String get showPassword => 'Show password';

  @override
  String get hidePassword => 'Hide password';

  @override
  String get home => 'Home';

  @override
  String get sites => 'Sites';

  @override
  String get sessions => 'Sessions';

  @override
  String get customers => 'Customers';

  @override
  String get payments => 'Payments';

  @override
  String get account => 'Account';

  @override
  String get signOut => 'Sign out';

  @override
  String get roleRejected =>
      'This app is for owners, admins, and viewers. Use the agent desk on the web.';

  @override
  String get invalidCredentials => 'Invalid credentials';

  @override
  String get tooManyAttempts => 'Too many login attempts';

  @override
  String get offline => 'You are offline.';

  @override
  String get unexpected => 'Something went wrong.';

  @override
  String get noSites => 'No sites yet. Add a router from the web admin.';

  @override
  String get noSessions => 'Nobody is online.';

  @override
  String get noCustomer => 'No customer with that phone.';

  @override
  String get noPayments => 'No payments in this list.';

  @override
  String get unknownSite => 'That site is not in this organization.';

  @override
  String get stale => 'Stale';

  @override
  String loadedAt(String time) {
    return 'Loaded $time';
  }

  @override
  String get revenueToday => 'Today';

  @override
  String get onlineSessions => 'Online';

  @override
  String get sitesUp => 'Sites up';

  @override
  String get downRouters => 'Down';

  @override
  String get alertsOff => 'Alerts are off';

  @override
  String get openSettings => 'Notification settings';

  @override
  String get biometric => 'Unlock with biometrics';

  @override
  String get unlockReason => 'Unlock Syntropy Pulse';

  @override
  String get unlock => 'Unlock';

  @override
  String get stillSignedIn => 'You\'re still signed in';

  @override
  String get sessionKept =>
      'Syntropy didn\'t answer. This phone keeps your sign-in until you sign out.';

  @override
  String get tryAgain => 'Try again';

  @override
  String get extend => 'Extend';

  @override
  String get revoke => 'Revoke';

  @override
  String get kick => 'Kick';

  @override
  String get extendAccess => 'Extend access';

  @override
  String get revokeAccess => 'Revoke access';

  @override
  String get kickAccess => 'Kick session';

  @override
  String get cancel => 'Cancel';

  @override
  String get minutes => 'Minutes';

  @override
  String confirmExtend(int minutes, String phone) {
    return 'Add $minutes minutes for $phone.';
  }

  @override
  String confirmRevoke(String phone) {
    return 'Access for $phone will stop.';
  }

  @override
  String confirmKick(String username) {
    return 'Disconnect $username.';
  }

  @override
  String get disconnectQueued => 'Disconnect queued';

  @override
  String get dataCapExhausted => 'Data cap exhausted';

  @override
  String get searchPhone => 'Phone number';

  @override
  String get search => 'Search';

  @override
  String get offlineStatus => 'Offline';

  @override
  String get onlineStatus => 'Online';

  @override
  String get noHandshake => 'no handshake';

  @override
  String get justNow => 'just now';

  @override
  String versionLabel(String version) {
    return 'Version $version';
  }

  @override
  String get vouchers => 'Vouchers';

  @override
  String get issueHelp =>
      'Pick a plan. One code can go straight to the customer who is waiting.';

  @override
  String get quantity => 'Quantity';

  @override
  String get customerPhone => 'Customer phone';

  @override
  String get generate => 'Generate';

  @override
  String get printVoucher => 'Print';

  @override
  String get whatsapp => 'WhatsApp';

  @override
  String get telegram => 'Telegram';

  @override
  String get share => 'Share';

  @override
  String get copied => 'Copied';

  @override
  String get noPackages => 'No active plans. Add one from the web admin.';

  @override
  String get voucherRole => 'Owners and admins issue vouchers.';

  @override
  String get codesOnce =>
      'These codes are shown once. Send or print them before you leave.';

  @override
  String get sessionDetail => 'Session';

  @override
  String get plan => 'Plan';

  @override
  String get phoneLabel => 'Phone';

  @override
  String get ipAddress => 'IP address';

  @override
  String get macAddress => 'MAC';

  @override
  String get started => 'Started';

  @override
  String get uptime => 'Uptime';

  @override
  String get expires => 'Expires';

  @override
  String get dataUsed => 'Data';

  @override
  String get download => 'Download';

  @override
  String get upload => 'Upload';

  @override
  String get status => 'Status';

  @override
  String get badQuantity => 'Quantity is 1 to 50.';

  @override
  String get badPhone => 'That phone is not a Nigerian number.';

  @override
  String get createPackage => 'Create Package';

  @override
  String get packageName => 'Plan name';

  @override
  String get serviceType => 'Service type';

  @override
  String get hotspot => 'Hotspot';

  @override
  String get pppoe => 'PPPoE';

  @override
  String get priceNaira => 'Price (₦)';

  @override
  String get duration => 'Duration';

  @override
  String get minutesUnit => 'Minutes';

  @override
  String get hoursUnit => 'Hours';

  @override
  String get daysUnit => 'Days';

  @override
  String get speedLimit => 'Speed limit';

  @override
  String get downloadMbps => 'Download speed';

  @override
  String get uploadMbps => 'Upload speed';

  @override
  String get dataCap => 'Data cap';

  @override
  String get unlimited => 'Unlimited';

  @override
  String get sharedDevices => 'Max devices';

  @override
  String get framedPool => 'Framed IP pool (optional)';

  @override
  String get packageCreated => 'Package created successfully';

  @override
  String get fillRequiredFields => 'Please check all required fields';

  @override
  String get invalidPrice => 'Price must be at least ₦50';

  @override
  String get cpuLoad => 'CPU';

  @override
  String get memoryUsed => 'RAM';

  @override
  String get diskUsed => 'Disk';

  @override
  String get temperature => 'Temp';

  @override
  String get liveStatus => 'Live';

  @override
  String get tunnelOffline => 'Tunnel offline — check WireGuard';

  @override
  String get noMetricsReported => 'No live metrics reported';

  @override
  String get board => 'Board';

  @override
  String get routerOs => 'RouterOS';

  @override
  String get expenses => 'Expenses';

  @override
  String get logExpense => 'Log Expense';

  @override
  String get recordExpense => 'Record Expense';

  @override
  String get totalExpenses => 'Total Expenses';

  @override
  String get expenseCategory => 'Category';

  @override
  String get expenseTitle => 'Description / Title';

  @override
  String get expenseAmount => 'Amount (₦)';

  @override
  String get expenseDate => 'Transaction Date';

  @override
  String get expenseNotes => 'Notes (Optional)';

  @override
  String get expenseRecorded => 'Expense recorded successfully';

  @override
  String get voidExpense => 'Void Expense';

  @override
  String get voidExpenseConfirm =>
      'Are you sure you want to void this expense?';

  @override
  String get noExpenses => 'No operating expenses logged yet';
}
