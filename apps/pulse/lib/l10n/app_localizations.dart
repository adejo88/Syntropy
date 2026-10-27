import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter/widgets.dart';
import 'package:flutter_localizations/flutter_localizations.dart';
import 'package:intl/intl.dart' as intl;

import 'app_localizations_en.dart';

// ignore_for_file: type=lint

/// Callers can lookup localized strings with an instance of AppLocalizations
/// returned by `AppLocalizations.of(context)`.
///
/// Applications need to include `AppLocalizations.delegate()` in their app's
/// `localizationDelegates` list, and the locales they support in the app's
/// `supportedLocales` list. For example:
///
/// ```dart
/// import 'l10n/app_localizations.dart';
///
/// return MaterialApp(
///   localizationsDelegates: AppLocalizations.localizationsDelegates,
///   supportedLocales: AppLocalizations.supportedLocales,
///   home: MyApplicationHome(),
/// );
/// ```
///
/// ## Update pubspec.yaml
///
/// Please make sure to update your pubspec.yaml to include the following
/// packages:
///
/// ```yaml
/// dependencies:
///   # Internationalization support.
///   flutter_localizations:
///     sdk: flutter
///   intl: any # Use the pinned version from flutter_localizations
///
///   # Rest of dependencies
/// ```
///
/// ## iOS Applications
///
/// iOS applications define key application metadata, including supported
/// locales, in an Info.plist file that is built into the application bundle.
/// To configure the locales supported by your app, you’ll need to edit this
/// file.
///
/// First, open your project’s ios/Runner.xcworkspace Xcode workspace file.
/// Then, in the Project Navigator, open the Info.plist file under the Runner
/// project’s Runner folder.
///
/// Next, select the Information Property List item, select Add Item from the
/// Editor menu, then select Localizations from the pop-up menu.
///
/// Select and expand the newly-created Localizations item then, for each
/// locale your application supports, add a new item and select the locale
/// you wish to add from the pop-up menu in the Value field. This list should
/// be consistent with the languages listed in the AppLocalizations.supportedLocales
/// property.
abstract class AppLocalizations {
  AppLocalizations(String locale)
    : localeName = intl.Intl.canonicalizedLocale(locale.toString());

  final String localeName;

  static AppLocalizations? of(BuildContext context) {
    return Localizations.of<AppLocalizations>(context, AppLocalizations);
  }

  static const LocalizationsDelegate<AppLocalizations> delegate =
      _AppLocalizationsDelegate();

  /// A list of this localizations delegate along with the default localizations
  /// delegates.
  ///
  /// Returns a list of localizations delegates containing this delegate along with
  /// GlobalMaterialLocalizations.delegate, GlobalCupertinoLocalizations.delegate,
  /// and GlobalWidgetsLocalizations.delegate.
  ///
  /// Additional delegates can be added by appending to this list in
  /// MaterialApp. This list does not have to be used at all if a custom list
  /// of delegates is preferred or required.
  static const List<LocalizationsDelegate<dynamic>> localizationsDelegates =
      <LocalizationsDelegate<dynamic>>[
        delegate,
        GlobalMaterialLocalizations.delegate,
        GlobalCupertinoLocalizations.delegate,
        GlobalWidgetsLocalizations.delegate,
      ];

  /// A list of this localizations delegate's supported locales.
  static const List<Locale> supportedLocales = <Locale>[Locale('en')];

  /// No description provided for @appTitle.
  ///
  /// In en, this message translates to:
  /// **'Syntropy Pulse'**
  String get appTitle;

  /// No description provided for @signIn.
  ///
  /// In en, this message translates to:
  /// **'Sign in'**
  String get signIn;

  /// No description provided for @email.
  ///
  /// In en, this message translates to:
  /// **'Email'**
  String get email;

  /// No description provided for @password.
  ///
  /// In en, this message translates to:
  /// **'Password'**
  String get password;

  /// No description provided for @showPassword.
  ///
  /// In en, this message translates to:
  /// **'Show password'**
  String get showPassword;

  /// No description provided for @hidePassword.
  ///
  /// In en, this message translates to:
  /// **'Hide password'**
  String get hidePassword;

  /// No description provided for @home.
  ///
  /// In en, this message translates to:
  /// **'Home'**
  String get home;

  /// No description provided for @sites.
  ///
  /// In en, this message translates to:
  /// **'Sites'**
  String get sites;

  /// No description provided for @sessions.
  ///
  /// In en, this message translates to:
  /// **'Sessions'**
  String get sessions;

  /// No description provided for @customers.
  ///
  /// In en, this message translates to:
  /// **'Customers'**
  String get customers;

  /// No description provided for @payments.
  ///
  /// In en, this message translates to:
  /// **'Payments'**
  String get payments;

  /// No description provided for @account.
  ///
  /// In en, this message translates to:
  /// **'Account'**
  String get account;

  /// No description provided for @signOut.
  ///
  /// In en, this message translates to:
  /// **'Sign out'**
  String get signOut;

  /// No description provided for @roleRejected.
  ///
  /// In en, this message translates to:
  /// **'This app is for owners, admins, and viewers. Use the agent desk on the web.'**
  String get roleRejected;

  /// No description provided for @invalidCredentials.
  ///
  /// In en, this message translates to:
  /// **'Invalid credentials'**
  String get invalidCredentials;

  /// No description provided for @tooManyAttempts.
  ///
  /// In en, this message translates to:
  /// **'Too many login attempts'**
  String get tooManyAttempts;

  /// No description provided for @offline.
  ///
  /// In en, this message translates to:
  /// **'You are offline.'**
  String get offline;

  /// No description provided for @unexpected.
  ///
  /// In en, this message translates to:
  /// **'Something went wrong.'**
  String get unexpected;

  /// No description provided for @noSites.
  ///
  /// In en, this message translates to:
  /// **'No sites yet. Add a router from the web admin.'**
  String get noSites;

  /// No description provided for @noSessions.
  ///
  /// In en, this message translates to:
  /// **'Nobody is online.'**
  String get noSessions;

  /// No description provided for @noCustomer.
  ///
  /// In en, this message translates to:
  /// **'No customer with that phone.'**
  String get noCustomer;

  /// No description provided for @noPayments.
  ///
  /// In en, this message translates to:
  /// **'No payments in this list.'**
  String get noPayments;

  /// No description provided for @unknownSite.
  ///
  /// In en, this message translates to:
  /// **'That site is not in this organization.'**
  String get unknownSite;

  /// No description provided for @stale.
  ///
  /// In en, this message translates to:
  /// **'Stale'**
  String get stale;

  /// No description provided for @loadedAt.
  ///
  /// In en, this message translates to:
  /// **'Loaded {time}'**
  String loadedAt(String time);

  /// No description provided for @revenueToday.
  ///
  /// In en, this message translates to:
  /// **'Today'**
  String get revenueToday;

  /// No description provided for @onlineSessions.
  ///
  /// In en, this message translates to:
  /// **'Online'**
  String get onlineSessions;

  /// No description provided for @sitesUp.
  ///
  /// In en, this message translates to:
  /// **'Sites up'**
  String get sitesUp;

  /// No description provided for @downRouters.
  ///
  /// In en, this message translates to:
  /// **'Down'**
  String get downRouters;

  /// No description provided for @alertsOff.
  ///
  /// In en, this message translates to:
  /// **'Alerts are off'**
  String get alertsOff;

  /// No description provided for @openSettings.
  ///
  /// In en, this message translates to:
  /// **'Notification settings'**
  String get openSettings;

  /// No description provided for @biometric.
  ///
  /// In en, this message translates to:
  /// **'Unlock with biometrics'**
  String get biometric;

  /// No description provided for @unlockReason.
  ///
  /// In en, this message translates to:
  /// **'Unlock Syntropy Pulse'**
  String get unlockReason;

  /// No description provided for @unlock.
  ///
  /// In en, this message translates to:
  /// **'Unlock'**
  String get unlock;

  /// No description provided for @stillSignedIn.
  ///
  /// In en, this message translates to:
  /// **'You\'re still signed in'**
  String get stillSignedIn;

  /// No description provided for @sessionKept.
  ///
  /// In en, this message translates to:
  /// **'Syntropy didn\'t answer. This phone keeps your sign-in until you sign out.'**
  String get sessionKept;

  /// No description provided for @tryAgain.
  ///
  /// In en, this message translates to:
  /// **'Try again'**
  String get tryAgain;

  /// No description provided for @extend.
  ///
  /// In en, this message translates to:
  /// **'Extend'**
  String get extend;

  /// No description provided for @revoke.
  ///
  /// In en, this message translates to:
  /// **'Revoke'**
  String get revoke;

  /// No description provided for @kick.
  ///
  /// In en, this message translates to:
  /// **'Kick'**
  String get kick;

  /// No description provided for @extendAccess.
  ///
  /// In en, this message translates to:
  /// **'Extend access'**
  String get extendAccess;

  /// No description provided for @revokeAccess.
  ///
  /// In en, this message translates to:
  /// **'Revoke access'**
  String get revokeAccess;

  /// No description provided for @kickAccess.
  ///
  /// In en, this message translates to:
  /// **'Kick session'**
  String get kickAccess;

  /// No description provided for @cancel.
  ///
  /// In en, this message translates to:
  /// **'Cancel'**
  String get cancel;

  /// No description provided for @minutes.
  ///
  /// In en, this message translates to:
  /// **'Minutes'**
  String get minutes;

  /// No description provided for @confirmExtend.
  ///
  /// In en, this message translates to:
  /// **'Add {minutes} minutes for {phone}.'**
  String confirmExtend(int minutes, String phone);

  /// No description provided for @confirmRevoke.
  ///
  /// In en, this message translates to:
  /// **'Access for {phone} will stop.'**
  String confirmRevoke(String phone);

  /// No description provided for @confirmKick.
  ///
  /// In en, this message translates to:
  /// **'Disconnect {username}.'**
  String confirmKick(String username);

  /// No description provided for @disconnectQueued.
  ///
  /// In en, this message translates to:
  /// **'Disconnect queued'**
  String get disconnectQueued;

  /// No description provided for @dataCapExhausted.
  ///
  /// In en, this message translates to:
  /// **'Data cap exhausted'**
  String get dataCapExhausted;

  /// No description provided for @searchPhone.
  ///
  /// In en, this message translates to:
  /// **'Phone number'**
  String get searchPhone;

  /// No description provided for @search.
  ///
  /// In en, this message translates to:
  /// **'Search'**
  String get search;

  /// No description provided for @offlineStatus.
  ///
  /// In en, this message translates to:
  /// **'Offline'**
  String get offlineStatus;

  /// No description provided for @onlineStatus.
  ///
  /// In en, this message translates to:
  /// **'Online'**
  String get onlineStatus;

  /// No description provided for @noHandshake.
  ///
  /// In en, this message translates to:
  /// **'no handshake'**
  String get noHandshake;

  /// No description provided for @justNow.
  ///
  /// In en, this message translates to:
  /// **'just now'**
  String get justNow;

  /// No description provided for @versionLabel.
  ///
  /// In en, this message translates to:
  /// **'Version {version}'**
  String versionLabel(String version);

  /// No description provided for @vouchers.
  ///
  /// In en, this message translates to:
  /// **'Vouchers'**
  String get vouchers;

  /// No description provided for @issueHelp.
  ///
  /// In en, this message translates to:
  /// **'Pick a plan. One code can go straight to the customer who is waiting.'**
  String get issueHelp;

  /// No description provided for @quantity.
  ///
  /// In en, this message translates to:
  /// **'Quantity'**
  String get quantity;

  /// No description provided for @customerPhone.
  ///
  /// In en, this message translates to:
  /// **'Customer phone'**
  String get customerPhone;

  /// No description provided for @generate.
  ///
  /// In en, this message translates to:
  /// **'Generate'**
  String get generate;

  /// No description provided for @printVoucher.
  ///
  /// In en, this message translates to:
  /// **'Print'**
  String get printVoucher;

  /// No description provided for @whatsapp.
  ///
  /// In en, this message translates to:
  /// **'WhatsApp'**
  String get whatsapp;

  /// No description provided for @telegram.
  ///
  /// In en, this message translates to:
  /// **'Telegram'**
  String get telegram;

  /// No description provided for @share.
  ///
  /// In en, this message translates to:
  /// **'Share'**
  String get share;

  /// No description provided for @copied.
  ///
  /// In en, this message translates to:
  /// **'Copied'**
  String get copied;

  /// No description provided for @noPackages.
  ///
  /// In en, this message translates to:
  /// **'No active plans. Add one from the web admin.'**
  String get noPackages;

  /// No description provided for @voucherRole.
  ///
  /// In en, this message translates to:
  /// **'Owners and admins issue vouchers.'**
  String get voucherRole;

  /// No description provided for @codesOnce.
  ///
  /// In en, this message translates to:
  /// **'These codes are shown once. Send or print them before you leave.'**
  String get codesOnce;

  /// No description provided for @sessionDetail.
  ///
  /// In en, this message translates to:
  /// **'Session'**
  String get sessionDetail;

  /// No description provided for @plan.
  ///
  /// In en, this message translates to:
  /// **'Plan'**
  String get plan;

  /// No description provided for @phoneLabel.
  ///
  /// In en, this message translates to:
  /// **'Phone'**
  String get phoneLabel;

  /// No description provided for @ipAddress.
  ///
  /// In en, this message translates to:
  /// **'IP address'**
  String get ipAddress;

  /// No description provided for @macAddress.
  ///
  /// In en, this message translates to:
  /// **'MAC'**
  String get macAddress;

  /// No description provided for @started.
  ///
  /// In en, this message translates to:
  /// **'Started'**
  String get started;

  /// No description provided for @uptime.
  ///
  /// In en, this message translates to:
  /// **'Uptime'**
  String get uptime;

  /// No description provided for @expires.
  ///
  /// In en, this message translates to:
  /// **'Expires'**
  String get expires;

  /// No description provided for @dataUsed.
  ///
  /// In en, this message translates to:
  /// **'Data'**
  String get dataUsed;

  /// No description provided for @download.
  ///
  /// In en, this message translates to:
  /// **'Download'**
  String get download;

  /// No description provided for @upload.
  ///
  /// In en, this message translates to:
  /// **'Upload'**
  String get upload;

  /// No description provided for @status.
  ///
  /// In en, this message translates to:
  /// **'Status'**
  String get status;

  /// No description provided for @badQuantity.
  ///
  /// In en, this message translates to:
  /// **'Quantity is 1 to 50.'**
  String get badQuantity;

  /// No description provided for @badPhone.
  ///
  /// In en, this message translates to:
  /// **'That phone is not a Nigerian number.'**
  String get badPhone;

  /// No description provided for @createPackage.
  ///
  /// In en, this message translates to:
  /// **'Create Package'**
  String get createPackage;

  /// No description provided for @packageName.
  ///
  /// In en, this message translates to:
  /// **'Plan name'**
  String get packageName;

  /// No description provided for @serviceType.
  ///
  /// In en, this message translates to:
  /// **'Service type'**
  String get serviceType;

  /// No description provided for @hotspot.
  ///
  /// In en, this message translates to:
  /// **'Hotspot'**
  String get hotspot;

  /// No description provided for @pppoe.
  ///
  /// In en, this message translates to:
  /// **'PPPoE'**
  String get pppoe;

  /// No description provided for @priceNaira.
  ///
  /// In en, this message translates to:
  /// **'Price (₦)'**
  String get priceNaira;

  /// No description provided for @duration.
  ///
  /// In en, this message translates to:
  /// **'Duration'**
  String get duration;

  /// No description provided for @minutesUnit.
  ///
  /// In en, this message translates to:
  /// **'Minutes'**
  String get minutesUnit;

  /// No description provided for @hoursUnit.
  ///
  /// In en, this message translates to:
  /// **'Hours'**
  String get hoursUnit;

  /// No description provided for @daysUnit.
  ///
  /// In en, this message translates to:
  /// **'Days'**
  String get daysUnit;

  /// No description provided for @speedLimit.
  ///
  /// In en, this message translates to:
  /// **'Speed limit'**
  String get speedLimit;

  /// No description provided for @downloadMbps.
  ///
  /// In en, this message translates to:
  /// **'Download speed'**
  String get downloadMbps;

  /// No description provided for @uploadMbps.
  ///
  /// In en, this message translates to:
  /// **'Upload speed'**
  String get uploadMbps;

  /// No description provided for @dataCap.
  ///
  /// In en, this message translates to:
  /// **'Data cap'**
  String get dataCap;

  /// No description provided for @unlimited.
  ///
  /// In en, this message translates to:
  /// **'Unlimited'**
  String get unlimited;

  /// No description provided for @sharedDevices.
  ///
  /// In en, this message translates to:
  /// **'Max devices'**
  String get sharedDevices;

  /// No description provided for @framedPool.
  ///
  /// In en, this message translates to:
  /// **'Framed IP pool (optional)'**
  String get framedPool;

  /// No description provided for @packageCreated.
  ///
  /// In en, this message translates to:
  /// **'Package created successfully'**
  String get packageCreated;

  /// No description provided for @fillRequiredFields.
  ///
  /// In en, this message translates to:
  /// **'Please check all required fields'**
  String get fillRequiredFields;

  /// No description provided for @invalidPrice.
  ///
  /// In en, this message translates to:
  /// **'Price must be at least ₦50'**
  String get invalidPrice;

  /// No description provided for @cpuLoad.
  ///
  /// In en, this message translates to:
  /// **'CPU'**
  String get cpuLoad;

  /// No description provided for @memoryUsed.
  ///
  /// In en, this message translates to:
  /// **'RAM'**
  String get memoryUsed;

  /// No description provided for @diskUsed.
  ///
  /// In en, this message translates to:
  /// **'Disk'**
  String get diskUsed;

  /// No description provided for @temperature.
  ///
  /// In en, this message translates to:
  /// **'Temp'**
  String get temperature;

  /// No description provided for @liveStatus.
  ///
  /// In en, this message translates to:
  /// **'Live'**
  String get liveStatus;

  /// No description provided for @tunnelOffline.
  ///
  /// In en, this message translates to:
  /// **'Tunnel offline — check WireGuard'**
  String get tunnelOffline;

  /// No description provided for @noMetricsReported.
  ///
  /// In en, this message translates to:
  /// **'No live metrics reported'**
  String get noMetricsReported;

  /// No description provided for @board.
  ///
  /// In en, this message translates to:
  /// **'Board'**
  String get board;

  /// No description provided for @routerOs.
  ///
  /// In en, this message translates to:
  /// **'RouterOS'**
  String get routerOs;

  /// No description provided for @expenses.
  ///
  /// In en, this message translates to:
  /// **'Expenses'**
  String get expenses;

  /// No description provided for @logExpense.
  ///
  /// In en, this message translates to:
  /// **'Log Expense'**
  String get logExpense;

  /// No description provided for @recordExpense.
  ///
  /// In en, this message translates to:
  /// **'Record Expense'**
  String get recordExpense;

  /// No description provided for @totalExpenses.
  ///
  /// In en, this message translates to:
  /// **'Total Expenses'**
  String get totalExpenses;

  /// No description provided for @expenseCategory.
  ///
  /// In en, this message translates to:
  /// **'Category'**
  String get expenseCategory;

  /// No description provided for @expenseTitle.
  ///
  /// In en, this message translates to:
  /// **'Description / Title'**
  String get expenseTitle;

  /// No description provided for @expenseAmount.
  ///
  /// In en, this message translates to:
  /// **'Amount (₦)'**
  String get expenseAmount;

  /// No description provided for @expenseDate.
  ///
  /// In en, this message translates to:
  /// **'Transaction Date'**
  String get expenseDate;

  /// No description provided for @expenseNotes.
  ///
  /// In en, this message translates to:
  /// **'Notes (Optional)'**
  String get expenseNotes;

  /// No description provided for @expenseRecorded.
  ///
  /// In en, this message translates to:
  /// **'Expense recorded successfully'**
  String get expenseRecorded;

  /// No description provided for @voidExpense.
  ///
  /// In en, this message translates to:
  /// **'Void Expense'**
  String get voidExpense;

  /// No description provided for @voidExpenseConfirm.
  ///
  /// In en, this message translates to:
  /// **'Are you sure you want to void this expense?'**
  String get voidExpenseConfirm;

  /// No description provided for @noExpenses.
  ///
  /// In en, this message translates to:
  /// **'No operating expenses logged yet'**
  String get noExpenses;
}

class _AppLocalizationsDelegate
    extends LocalizationsDelegate<AppLocalizations> {
  const _AppLocalizationsDelegate();

  @override
  Future<AppLocalizations> load(Locale locale) {
    return SynchronousFuture<AppLocalizations>(lookupAppLocalizations(locale));
  }

  @override
  bool isSupported(Locale locale) =>
      <String>['en'].contains(locale.languageCode);

  @override
  bool shouldReload(_AppLocalizationsDelegate old) => false;
}

AppLocalizations lookupAppLocalizations(Locale locale) {
  // Lookup logic when only language code is specified.
  switch (locale.languageCode) {
    case 'en':
      return AppLocalizationsEn();
  }

  throw FlutterError(
    'AppLocalizations.delegate failed to load unsupported locale "$locale". This is likely '
    'an issue with the localizations generation tool. Please file an issue '
    'on GitHub with a reproducible sample app and the gen-l10n configuration '
    'that was used.',
  );
}
