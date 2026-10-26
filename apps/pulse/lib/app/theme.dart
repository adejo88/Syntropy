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
    this.onBrand = const Color(0xFFFFFFFF),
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

  /// Label and icon color on a cobalt fill. White in both themes.
  final Color onBrand;
  final Color foreground;
  final Color mutedForeground;

  /// Sera Dark Theme with Syntropy Company Branding:
  /// - Base background: oklch(0.141 0.005 285.823) -> zinc-950 (#09090B)
  /// - Surface card: oklch(0.21 0.006 285.885) -> zinc-900 (#141416)
  /// - Surface highlight / secondary: oklch(0.274 0.006 286.033) -> zinc-800 (#202024)
  /// - Border: oklch(1 0 0 / 10%) -> 10% white alpha (#1AFFFFFF)
  /// - Foreground: oklch(0.985 0 0) -> #FAFAFA
  /// - Muted foreground: oklch(0.705 0.015 286.067) -> #A1A1AA
  /// Sera Dark Theme with Syntropy Company Branding (shadcn base-sera):
  /// - Base background: #070A0F (web --background: #070a0f)
  /// - Surface card: #171717 (web --card: oklch(0.205 0 0))
  /// - Surface highlight / secondary: #27272A (web --secondary: oklch(0.274 0.006 286.033))
  /// - Deep space / sidebar: #0B1220 (web --sidebar: #0b1220)
  /// - Border: 10% white alpha #1AFFFFFF (web --border: oklch(1 0 0 / 10%))
  /// - Foreground: #FAFAFA (web --foreground: oklch(0.985 0 0))
  /// - Muted foreground: #A1A1A1 (web --muted-foreground: oklch(0.708 0 0))
  /// - Brand cobalt fill: #0069A8 with white onBrand. Buttons keep this in both themes.
  /// - On-surface accent (cyan / brand sky): #38BDF8 so icons and text stay visible on void.
  /// - Brand cobalt token: #0069A8
  /// - Brand teal: #00B8A9
  /// - Semantic destructive: #FF6467 (web --destructive: oklch(0.704 0.191 22.216))
  /// - Semantic success: #22C55E (web --success: #22c55e)
  /// - Semantic warning: #F59E0B
  static const standard = PulseColors(
    voidBlack: Color(0xFF070A0F),
    deepSpace: Color(0xFF0B1220),
    cyan: Color(0xFF38BDF8),
    mint: Color(0xFF22C55E),
    silver: Color(0xFFA1A1A1),
    warning: Color(0xFFF59E0B),
    danger: Color(0xFFFF6467),
    surfaceCard: Color(0xFF171717),
    surfaceHighlight: Color(0xFF27272A),
    borderSubtle: Color(0x1AFFFFFF),
    brandTeal: Color(0xFF00B8A9),
    brandCobalt: Color(0xFF0069A8),
    brandSky: Color(0xFF38BDF8),
    onBrand: Color(0xFFFFFFFF),
    foreground: Color(0xFFFAFAFA),
    mutedForeground: Color(0xFFA1A1A1),
  );

  static const PulseColors dark = standard;

  /// Sera Light Theme with Syntropy Company Branding (shadcn base-sera):
  /// - Base background: #F8FAFC so white cards stay visible (web portal background)
  /// - Surface card: #FFFFFF (web --card: oklch(1 0 0))
  /// - Surface highlight / secondary: #F4F4F5 (web --secondary: oklch(0.967 0.001 286.375))
  /// - Deep space / sidebar: #F1F5F9 (web --sidebar: #f1f5f9)
  /// - Border: #E5E5E5 (web --border: oklch(0.922 0 0))
  /// - Foreground: #0A0A0A (web --foreground: oklch(0.145 0 0))
  /// - Muted foreground: #737373 (web --muted-foreground: oklch(0.556 0 0))
  /// - Brand primary: #0069A8 (web --primary: oklch(0.5 0.134 242.749))
  /// - Brand teal: #00B8A9
  /// - Brand cobalt: #0069A8
  /// - Brand sky: #0069A8
  /// - Semantic destructive: #E7000B (web --destructive: oklch(0.577 0.245 27.325))
  /// - Semantic success: #16A34A (web --success: #16a34a)
  /// - Semantic warning: #D97706
  static const PulseColors light = PulseColors(
    voidBlack: Color(0xFFF8FAFC),
    deepSpace: Color(0xFFF1F5F9),
    cyan: Color(0xFF0069A8),
    mint: Color(0xFF16A34A),
    silver: Color(0xFF737373),
    warning: Color(0xFFD97706),
    danger: Color(0xFFE7000B),
    surfaceCard: Color(0xFFFFFFFF),
    surfaceHighlight: Color(0xFFF4F4F5),
    borderSubtle: Color(0xFFE5E5E5),
    brandTeal: Color(0xFF0F766E),
    brandCobalt: Color(0xFF0069A8),
    brandSky: Color(0xFF0069A8),
    onBrand: Color(0xFFFFFFFF),
    foreground: Color(0xFF0A0A0A),
    mutedForeground: Color(0xFF737373),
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
    Color? onBrand,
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
      onBrand: onBrand ?? this.onBrand,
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
      onBrand: Color.lerp(onBrand, other.onBrand, t) ?? onBrand,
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
  final scheme = isDark
      ? ColorScheme.dark(
          surface: colors.voidBlack,
          primary: colors.brandCobalt,
          onPrimary: colors.onBrand,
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
          primary: colors.brandCobalt,
          onPrimary: colors.onBrand,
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
    borderRadius: BorderRadius.zero,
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
        borderRadius: BorderRadius.zero,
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
      indicatorShape: const RoundedRectangleBorder(borderRadius: BorderRadius.zero),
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
        borderRadius: BorderRadius.zero,
        borderSide: BorderSide(color: colors.borderSubtle),
      ),
      enabledBorder: OutlineInputBorder(
        borderRadius: BorderRadius.zero,
        borderSide: BorderSide(color: colors.borderSubtle),
      ),
      focusedBorder: OutlineInputBorder(
        borderRadius: BorderRadius.zero,
        borderSide: BorderSide(color: colors.cyan, width: 1.5),
      ),
    ),
    filledButtonTheme: FilledButtonThemeData(
      style: FilledButton.styleFrom(
        minimumSize: const Size.fromHeight(48),
        backgroundColor: colors.brandCobalt,
        foregroundColor: colors.onBrand,
        textStyle: text.labelLarge?.copyWith(fontSize: 15, color: colors.onBrand, fontWeight: FontWeight.w600),
        shape: const RoundedRectangleBorder(borderRadius: BorderRadius.zero),
        elevation: 0,
      ),
    ),
    outlinedButtonTheme: OutlinedButtonThemeData(
      style: OutlinedButton.styleFrom(
        minimumSize: const Size.fromHeight(48),
        foregroundColor: colors.foreground,
        textStyle: text.labelLarge?.copyWith(fontSize: 14),
        side: BorderSide(color: colors.borderSubtle),
        shape: const RoundedRectangleBorder(borderRadius: BorderRadius.zero),
      ),
    ),
    textButtonTheme: TextButtonThemeData(
      style: TextButton.styleFrom(
        foregroundColor: colors.brandSky,
        textStyle: text.labelLarge?.copyWith(color: colors.brandSky),
        minimumSize: const Size(48, 44),
      ),
    ),
    progressIndicatorTheme: ProgressIndicatorThemeData(color: colors.cyan),
    textSelectionTheme: TextSelectionThemeData(
      cursorColor: colors.cyan,
      selectionColor: colors.cyan.withValues(alpha: 0.28),
      selectionHandleColor: colors.cyan,
    ),
    snackBarTheme: SnackBarThemeData(
      backgroundColor: colors.surfaceCard,
      contentTextStyle: text.bodyLarge,
      behavior: SnackBarBehavior.floating,
      shape: shape,
    ),
    dialogTheme: DialogThemeData(
      backgroundColor: colors.surfaceCard,
      surfaceTintColor: Colors.transparent,
      shape: shape,
    ),
    bottomSheetTheme: BottomSheetThemeData(
      backgroundColor: colors.surfaceCard,
      surfaceTintColor: Colors.transparent,
      shape: shape,
    ),
    popupMenuTheme: PopupMenuThemeData(
      color: colors.surfaceCard,
      surfaceTintColor: Colors.transparent,
      shape: shape,
    ),
    chipTheme: ChipThemeData(
      backgroundColor: colors.surfaceHighlight,
      side: BorderSide(color: colors.borderSubtle),
      shape: const RoundedRectangleBorder(borderRadius: BorderRadius.zero),
      labelStyle: text.labelSmall,
    ),
    elevatedButtonTheme: ElevatedButtonThemeData(
      style: ElevatedButton.styleFrom(
        minimumSize: const Size.fromHeight(48),
        backgroundColor: colors.brandCobalt,
        foregroundColor: colors.onBrand,
        textStyle: text.labelLarge?.copyWith(fontSize: 15, color: colors.onBrand, fontWeight: FontWeight.w600),
        shape: const RoundedRectangleBorder(borderRadius: BorderRadius.zero),
        elevation: 0,
      ),
    ),
    segmentedButtonTheme: const SegmentedButtonThemeData(
      style: ButtonStyle(
        shape: WidgetStatePropertyAll(RoundedRectangleBorder(borderRadius: BorderRadius.zero)),
      ),
    ),
  );
}
