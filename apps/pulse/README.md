# Syntropy Pulse

Operator phone for a Syntropy organization. It is a Flutter client of Core `/v1` (`ng.com.syntropy.pulse`). Cashiers and agents stay on the web agent desk.

## Run

Staging talks to the local Docker API on port 8088 (`syntropy-dev-api`). The iOS simulator uses `127.0.0.1`. The Android emulator reaches the host at `10.0.2.2:8088`. Sign-in is prefilled with the local seed owner `admin@syntropy.local`.

```bash
cd apps/pulse
flutter run --flavor staging --dart-define-from-file=config/staging.json -t lib/main_staging.dart
flutter run --flavor production --dart-define-from-file=config/production.json -t lib/main_production.dart
```

Release builds refuse an API origin that does not start with `https://`. Debug builds may use cleartext for the lab API. Production manifests do not set `usesCleartextTraffic`.

```bash
flutter analyze
flutter test
```

## Outage push

Firebase config files are not in git. A release build checks that the flavor file exists:

```bash
sh tool/check_firebase_config.sh staging
sh tool/check_firebase_config.sh production
```

Expected paths:

- `android/app/src/staging/google-services.json`
- `android/app/src/production/google-services.json`
- `ios/config/staging/GoogleService-Info.plist`
- `ios/config/production/GoogleService-Info.plist`

The app registers through `POST /v1/me/devices` when a push token source is granted. Without those files the default gateway reports push unavailable, and Home, sites, sessions, and customer actions still work. Denied notification permission shows “Alerts are off” on Home.

`firebase_messaging` is not linked in this tree. The Android Gradle plugin fails a lab build when `google-services.json` is absent, and the lab flavor has to compile against local Core. Drop the files above in place before adding the plugin for a store binary.
