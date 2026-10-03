import 'package:flutter/material.dart';

class PulseColors extends ThemeExtension<PulseColors> {
  const PulseColors({
    required this.voidBlack,
    required this.deepSpace,
    required this.cyan,
    required this.mint,
    required this.silver,
    required this.warning,
    required this.danger,
  });

  final Color voidBlack;
  final Color deepSpace;
  final Color cyan;
  final Color mint;
  final Color silver;
  final Color warning;
  final Color danger;

  static const standard = PulseColors(
    voidBlack: Color(0xFF070A0F),
    deepSpace: Color(0xFF0B1220),
    cyan: Color(0xFF22D3EE),
    mint: Color(0xFF3DDC97),
    silver: Color(0xFFC5CDD6),
    warning: Color(0xFFF5A524),
    danger: Color(0xFFE5484D),
  );

  @override
  PulseColors copyWith({
    Color? voidBlack,
    Color? deepSpace,
    Color? cyan,
    Color? mint,
    Color? silver,
    Color? warning,
    Color? danger,
  }) {
    return PulseColors(
      voidBlack: voidBlack ?? this.voidBlack,
      deepSpace: deepSpace ?? this.deepSpace,
      cyan: cyan ?? this.cyan,
      mint: mint ?? this.mint,
      silver: silver ?? this.silver,
      warning: warning ?? this.warning,
      danger: danger ?? this.danger,
    );
  }

  @override
  PulseColors lerp(ThemeExtension<PulseColors>? other, double t) => this;
}

PulseColors pulseColorsOf(BuildContext context) {
  return Theme.of(context).extension<PulseColors>() ?? PulseColors.standard;
}

ThemeData pulseTheme() {
  const colors = PulseColors.standard;
  const radius = 12.0;
  final scheme = ColorScheme.dark(
    surface: colors.voidBlack,
    primary: colors.cyan,
    onPrimary: colors.voidBlack,
    secondary: colors.deepSpace,
    onSecondary: colors.silver,
    onSurface: Colors.white,
    onSurfaceVariant: colors.silver,
    outline: colors.silver.withValues(alpha: 0.28),
    error: colors.danger,
    surfaceContainer: colors.deepSpace,
  );
  final base = ThemeData(
    useMaterial3: true,
    brightness: Brightness.dark,
    colorScheme: scheme,
    scaffoldBackgroundColor: colors.voidBlack,
    extensions: const [colors],
  );
  final text = base.textTheme.copyWith(
    displaySmall: base.textTheme.displaySmall?.copyWith(fontSize: 40, fontWeight: FontWeight.w700, letterSpacing: -1.2, height: 1.05, color: Colors.white),
    headlineMedium: base.textTheme.headlineMedium?.copyWith(fontSize: 28, fontWeight: FontWeight.w700, letterSpacing: -0.4, color: Colors.white),
    titleLarge: base.textTheme.titleLarge?.copyWith(fontSize: 20, fontWeight: FontWeight.w700, color: Colors.white),
    titleMedium: base.textTheme.titleMedium?.copyWith(fontSize: 16, fontWeight: FontWeight.w600, color: Colors.white),
    bodyLarge: base.textTheme.bodyLarge?.copyWith(fontSize: 16, height: 1.4, color: Colors.white),
    bodyMedium: base.textTheme.bodyMedium?.copyWith(fontSize: 14, height: 1.4, color: colors.silver),
    labelLarge: base.textTheme.labelLarge?.copyWith(fontSize: 13, fontWeight: FontWeight.w700, letterSpacing: 0.4, color: Colors.white),
    labelMedium: base.textTheme.labelMedium?.copyWith(fontSize: 12, fontWeight: FontWeight.w600, color: colors.silver),
  );
  final shape = RoundedRectangleBorder(borderRadius: BorderRadius.circular(radius));
  return base.copyWith(
    textTheme: text,
    iconTheme: IconThemeData(color: colors.silver),
    dividerColor: colors.silver.withValues(alpha: 0.16),
    appBarTheme: AppBarTheme(
      backgroundColor: colors.voidBlack,
      foregroundColor: Colors.white,
      elevation: 0,
      scrolledUnderElevation: 0,
      centerTitle: false,
      titleTextStyle: text.titleLarge,
    ),
    listTileTheme: ListTileThemeData(
      iconColor: colors.silver,
      textColor: Colors.white,
      contentPadding: const EdgeInsets.symmetric(horizontal: 20, vertical: 4),
    ),
    navigationBarTheme: NavigationBarThemeData(
      backgroundColor: colors.voidBlack,
      height: 64,
      elevation: 0,
      shadowColor: Colors.transparent,
      surfaceTintColor: Colors.transparent,
      indicatorColor: Colors.transparent,
      labelTextStyle: WidgetStateProperty.resolveWith((states) {
        final selected = states.contains(WidgetState.selected);
        return text.labelMedium!.copyWith(color: selected ? colors.cyan : colors.silver, fontWeight: FontWeight.w600);
      }),
      iconTheme: WidgetStateProperty.resolveWith((states) {
        final selected = states.contains(WidgetState.selected);
        return IconThemeData(color: selected ? colors.cyan : colors.silver);
      }),
    ),
    inputDecorationTheme: InputDecorationTheme(
      filled: true,
      fillColor: colors.deepSpace,
      labelStyle: text.bodyMedium,
      floatingLabelStyle: text.bodyMedium,
      hintStyle: text.bodyMedium?.copyWith(color: colors.silver.withValues(alpha: 0.7)),
      contentPadding: const EdgeInsets.symmetric(horizontal: 16, vertical: 16),
      border: OutlineInputBorder(borderRadius: BorderRadius.circular(radius), borderSide: BorderSide.none),
      enabledBorder: OutlineInputBorder(borderRadius: BorderRadius.circular(radius), borderSide: BorderSide.none),
      focusedBorder: OutlineInputBorder(
        borderRadius: BorderRadius.circular(radius),
        borderSide: BorderSide(color: colors.cyan, width: 1.4),
      ),
    ),
    filledButtonTheme: FilledButtonThemeData(
      style: FilledButton.styleFrom(
        minimumSize: const Size.fromHeight(52),
        backgroundColor: colors.cyan,
        foregroundColor: colors.voidBlack,
        textStyle: text.labelLarge?.copyWith(fontSize: 16, color: colors.voidBlack),
        shape: shape,
      ),
    ),
    outlinedButtonTheme: OutlinedButtonThemeData(
      style: OutlinedButton.styleFrom(
        minimumSize: const Size.fromHeight(52),
        foregroundColor: Colors.white,
        textStyle: text.labelLarge,
        side: BorderSide(color: colors.silver.withValues(alpha: 0.28)),
        shape: shape,
      ),
    ),
    textButtonTheme: TextButtonThemeData(
      style: TextButton.styleFrom(foregroundColor: colors.cyan, textStyle: text.labelLarge?.copyWith(color: colors.cyan)),
    ),
    snackBarTheme: SnackBarThemeData(
      backgroundColor: colors.deepSpace,
      contentTextStyle: text.bodyLarge,
      behavior: SnackBarBehavior.floating,
      shape: shape,
    ),
  );
}
