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
    this.surfaceCard = const Color(0xFF141416),
    this.surfaceHighlight = const Color(0xFF202024),
    this.borderSubtle = const Color(0x1AFFFFFF),
    this.brandTeal = const Color(0xFF00B8A9),
    this.brandCobalt = const Color(0xFF0284C7),
    this.brandSky = const Color(0xFF38BDF8),
    this.foreground = const Color(0xFFFAFAFA),
    this.mutedForeground = const Color(0xFFA1A1AA),
  });

  final Color voidBlack;
  final Color deepSpace;
  final Color cyan;
  final Color mint;
  final Color silver;
  final Color warning;
  final Color danger;
  final Color surfaceCard;
  final Color surfaceHighlight;
  final Color borderSubtle;
  final Color brandTeal;
  final Color brandCobalt;
  final Color brandSky;
  final Color foreground;
  final Color mutedForeground;

  /// Sera Dark Theme with Syntropy Company Branding:
  /// - Base background: oklch(0.141 0.005 285.823) -> zinc-950 (#09090B)
  /// - Surface card: oklch(0.21 0.006 285.885) -> zinc-900 (#141416)
  /// - Surface highlight / secondary: oklch(0.274 0.006 286.033) -> zinc-800 (#202024)
  /// - Border: oklch(1 0 0 / 10%) -> 10% white alpha (#1AFFFFFF)
  /// - Foreground: oklch(0.985 0 0) -> #FAFAFA
  /// - Muted foreground: oklch(0.705 0.015 286.067) -> #A1A1AA
  /// - Brand primary: Syntropy Cobalt #0284C7 & Sky #38BDF8 (web oklch(0.5 0.134 242.749))
  /// - Brand teal: Syntropy Identity #00B8A9
  /// - Semantic destructive: Sera destructive oklch(0.704 0.191 22.216) -> #FF6467
  static const standard = PulseColors(
    voidBlack: Color(0xFF09090B),
    deepSpace: Color(0xFF121215),
    cyan: Color(0xFF0284C7),
    mint: Color(0xFF10B981),
    silver: Color(0xFFA1A1AA),
    warning: Color(0xFFF59E0B),
    danger: Color(0xFFFF6467),
    surfaceCard: Color(0xFF141416),
    surfaceHighlight: Color(0xFF202024),
    borderSubtle: Color(0x1AFFFFFF),
    brandTeal: Color(0xFF00B8A9),
    brandCobalt: Color(0xFF0284C7),
    brandSky: Color(0xFF38BDF8),
    foreground: Color(0xFFFAFAFA),
    mutedForeground: Color(0xFFA1A1AA),
  );

  static const PulseColors dark = standard;

  /// Sera Light Theme with Syntropy Company Branding:
  /// - Base background: oklch(1 0 0) -> #FFFFFF
  /// - Surface card: oklch(1 0 0) -> #FFFFFF
  /// - Surface highlight / secondary: oklch(0.967 0.001 286.375) -> #F4F4F5
  /// - Border: oklch(0.92 0.004 286.32) -> #E4E4E7
  /// - Foreground: oklch(0.141 0.005 285.823) -> #09090B
  /// - Muted foreground: oklch(0.552 0.016 285.938) -> #71717A
  /// - Brand primary: Syntropy Cobalt #0284C7
  /// - Brand teal: Syntropy Identity #00B8A9
  /// - Semantic destructive: #DC2626
  static const PulseColors light = PulseColors(
    voidBlack: Color(0xFFFFFFFF),
    deepSpace: Color(0xFFF4F4F5),
    cyan: Color(0xFF0284C7),
    mint: Color(0xFF16A34A),
    silver: Color(0xFF71717A),
    warning: Color(0xFFD97706),
    danger: Color(0xFFDC2626),
    surfaceCard: Color(0xFFFFFFFF),
    surfaceHighlight: Color(0xFFF4F4F5),
    borderSubtle: Color(0xFFE4E4E7),
    brandTeal: Color(0xFF00B8A9),
    brandCobalt: Color(0xFF0284C7),
    brandSky: Color(0xFF0284C7),
    foreground: Color(0xFF09090B),
    mutedForeground: Color(0xFF71717A),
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
    Color? surfaceCard,
    Color? surfaceHighlight,
    Color? borderSubtle,
    Color? brandTeal,
    Color? brandCobalt,
    Color? brandSky,
    Color? foreground,
    Color? mutedForeground,
  }) {
    return PulseColors(
      voidBlack: voidBlack ?? this.voidBlack,
      deepSpace: deepSpace ?? this.deepSpace,
      cyan: cyan ?? this.cyan,
      mint: mint ?? this.mint,
      silver: silver ?? this.silver,
      warning: warning ?? this.warning,
      danger: danger ?? this.danger,
      surfaceCard: surfaceCard ?? this.surfaceCard,
      surfaceHighlight: surfaceHighlight ?? this.surfaceHighlight,
      borderSubtle: borderSubtle ?? this.borderSubtle,
      brandTeal: brandTeal ?? this.brandTeal,
      brandCobalt: brandCobalt ?? this.brandCobalt,
      brandSky: brandSky ?? this.brandSky,
      foreground: foreground ?? this.foreground,
      mutedForeground: mutedForeground ?? this.mutedForeground,
    );
  }

  @override
  PulseColors lerp(ThemeExtension<PulseColors>? other, double t) {
    if (other is! PulseColors) return this;
    return PulseColors(
      voidBlack: Color.lerp(voidBlack, other.voidBlack, t) ?? voidBlack,
      deepSpace: Color.lerp(deepSpace, other.deepSpace, t) ?? deepSpace,
      cyan: Color.lerp(cyan, other.cyan, t) ?? cyan,
      mint: Color.lerp(mint, other.mint, t) ?? mint,
      silver: Color.lerp(silver, other.silver, t) ?? silver,
      warning: Color.lerp(warning, other.warning, t) ?? warning,
      danger: Color.lerp(danger, other.danger, t) ?? danger,
      surfaceCard: Color.lerp(surfaceCard, other.surfaceCard, t) ?? surfaceCard,
      surfaceHighlight: Color.lerp(surfaceHighlight, other.surfaceHighlight, t) ?? surfaceHighlight,
      borderSubtle: Color.lerp(borderSubtle, other.borderSubtle, t) ?? borderSubtle,
      brandTeal: Color.lerp(brandTeal, other.brandTeal, t) ?? brandTeal,
      brandCobalt: Color.lerp(brandCobalt, other.brandCobalt, t) ?? brandCobalt,
      brandSky: Color.lerp(brandSky, other.brandSky, t) ?? brandSky,
      foreground: Color.lerp(foreground, other.foreground, t) ?? foreground,
      mutedForeground: Color.lerp(mutedForeground, other.mutedForeground, t) ?? mutedForeground,
    );
  }
}

PulseColors pulseColorsOf(BuildContext context) {
  return Theme.of(context).extension<PulseColors>() ?? PulseColors.standard;
}

ThemeData pulseTheme({Brightness brightness = Brightness.dark}) {
  final isDark = brightness == Brightness.dark;
  final colors = isDark ? PulseColors.dark : PulseColors.light;
  const radius = 8.0;
  final scheme = isDark
      ? ColorScheme.dark(
          surface: colors.voidBlack,
          primary: colors.cyan,
          onPrimary: Colors.white,
          secondary: colors.surfaceHighlight,
          onSecondary: colors.foreground,
          onSurface: colors.foreground,
          onSurfaceVariant: colors.silver,
          outline: colors.borderSubtle,
          error: colors.danger,
          surfaceContainer: colors.surfaceCard,
          surfaceContainerHighest: colors.surfaceHighlight,
        )
      : ColorScheme.light(
          surface: colors.voidBlack,
          primary: colors.cyan,
          onPrimary: Colors.white,
          secondary: colors.surfaceHighlight,
          onSecondary: colors.foreground,
          onSurface: colors.foreground,
          onSurfaceVariant: colors.silver,
          outline: colors.borderSubtle,
          error: colors.danger,
          surfaceContainer: colors.surfaceCard,
          surfaceContainerHighest: colors.surfaceHighlight,
        );
  final base = ThemeData(
    useMaterial3: true,
    brightness: brightness,
    colorScheme: scheme,
    scaffoldBackgroundColor: colors.voidBlack,
    extensions: [colors],
  );
  final text = base.textTheme.copyWith(
    displaySmall: base.textTheme.displaySmall?.copyWith(
      fontSize: 34,
      fontWeight: FontWeight.w700,
      letterSpacing: -0.8,
      height: 1.1,
      color: colors.foreground,
      fontFeatures: const [FontFeature.tabularFigures()],
    ),
    headlineMedium: base.textTheme.headlineMedium?.copyWith(
      fontSize: 24,
      fontWeight: FontWeight.w700,
      letterSpacing: -0.3,
      color: colors.foreground,
    ),
    titleLarge: base.textTheme.titleLarge?.copyWith(
      fontSize: 18,
      fontWeight: FontWeight.w700,
      letterSpacing: -0.2,
      color: colors.foreground,
      fontFeatures: const [FontFeature.tabularFigures()],
    ),
    titleMedium: base.textTheme.titleMedium?.copyWith(
      fontSize: 15,
      fontWeight: FontWeight.w600,
      color: colors.foreground,
      fontFeatures: const [FontFeature.tabularFigures()],
    ),
    bodyLarge: base.textTheme.bodyLarge?.copyWith(
      fontSize: 14,
      height: 1.45,
      color: colors.foreground,
    ),
    bodyMedium: base.textTheme.bodyMedium?.copyWith(
      fontSize: 13,
      height: 1.45,
      color: colors.silver,
    ),
    labelLarge: base.textTheme.labelLarge?.copyWith(
      fontSize: 14,
      fontWeight: FontWeight.w600,
      letterSpacing: 0.2,
      color: colors.foreground,
    ),
    labelMedium: base.textTheme.labelMedium?.copyWith(
      fontSize: 12,
      fontWeight: FontWeight.w500,
      color: colors.silver,
    ),
    labelSmall: base.textTheme.labelSmall?.copyWith(
      fontSize: 11,
      fontWeight: FontWeight.w600,
      letterSpacing: 1.1,
      color: colors.silver,
      fontFeatures: const [FontFeature.tabularFigures()],
    ),
  );
  final shape = RoundedRectangleBorder(
    borderRadius: BorderRadius.circular(radius),
    side: BorderSide(color: colors.borderSubtle),
  );
  return base.copyWith(
    textTheme: text,
    iconTheme: IconThemeData(color: colors.silver),
    dividerColor: colors.borderSubtle,
    appBarTheme: AppBarTheme(
      backgroundColor: colors.voidBlack,
      foregroundColor: colors.foreground,
      elevation: 0,
      scrolledUnderElevation: 0,
      centerTitle: false,
      titleTextStyle: text.titleLarge,
    ),
    cardTheme: CardThemeData(
      color: colors.surfaceCard,
      elevation: 0,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(radius),
        side: BorderSide(color: colors.borderSubtle),
      ),
      margin: EdgeInsets.zero,
    ),
    listTileTheme: ListTileThemeData(
      iconColor: colors.silver,
      textColor: colors.foreground,
      contentPadding: const EdgeInsets.symmetric(horizontal: 16, vertical: 4),
    ),
    navigationBarTheme: NavigationBarThemeData(
      backgroundColor: colors.voidBlack,
      height: 64,
      elevation: 0,
      shadowColor: Colors.transparent,
      surfaceTintColor: Colors.transparent,
      indicatorColor: colors.cyan.withValues(alpha: 0.15),
      labelTextStyle: WidgetStateProperty.resolveWith((states) {
        final selected = states.contains(WidgetState.selected);
        return text.labelMedium!.copyWith(
          color: selected ? colors.brandSky : colors.silver,
          fontWeight: selected ? FontWeight.w600 : FontWeight.w500,
        );
      }),
      iconTheme: WidgetStateProperty.resolveWith((states) {
        final selected = states.contains(WidgetState.selected);
        return IconThemeData(
          color: selected ? colors.brandSky : colors.silver,
          size: 22,
        );
      }),
    ),
    inputDecorationTheme: InputDecorationTheme(
      filled: true,
      fillColor: colors.surfaceCard,
      labelStyle: text.bodyMedium,
      floatingLabelStyle: text.bodyMedium?.copyWith(color: colors.brandSky),
      hintStyle: text.bodyMedium?.copyWith(color: colors.silver.withValues(alpha: 0.6)),
      contentPadding: const EdgeInsets.symmetric(horizontal: 14, vertical: 14),
      border: OutlineInputBorder(
        borderRadius: BorderRadius.circular(radius),
        borderSide: BorderSide(color: colors.borderSubtle),
      ),
      enabledBorder: OutlineInputBorder(
        borderRadius: BorderRadius.circular(radius),
        borderSide: BorderSide(color: colors.borderSubtle),
      ),
      focusedBorder: OutlineInputBorder(
        borderRadius: BorderRadius.circular(radius),
        borderSide: BorderSide(color: colors.cyan, width: 1.5),
      ),
    ),
    filledButtonTheme: FilledButtonThemeData(
      style: FilledButton.styleFrom(
        minimumSize: const Size.fromHeight(48),
        backgroundColor: colors.cyan,
        foregroundColor: Colors.white,
        textStyle: text.labelLarge?.copyWith(fontSize: 15, color: Colors.white, fontWeight: FontWeight.w600),
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(radius)),
        elevation: 0,
      ),
    ),
    outlinedButtonTheme: OutlinedButtonThemeData(
      style: OutlinedButton.styleFrom(
        minimumSize: const Size.fromHeight(48),
        foregroundColor: colors.foreground,
        textStyle: text.labelLarge?.copyWith(fontSize: 14),
        side: BorderSide(color: colors.borderSubtle),
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(radius)),
      ),
    ),
    textButtonTheme: TextButtonThemeData(
      style: TextButton.styleFrom(
        foregroundColor: colors.brandSky,
        textStyle: text.labelLarge?.copyWith(color: colors.brandSky),
        minimumSize: const Size(48, 44),
      ),
    ),
    snackBarTheme: SnackBarThemeData(
      backgroundColor: colors.surfaceCard,
      contentTextStyle: text.bodyLarge,
      behavior: SnackBarBehavior.floating,
      shape: shape,
    ),
  );
}
