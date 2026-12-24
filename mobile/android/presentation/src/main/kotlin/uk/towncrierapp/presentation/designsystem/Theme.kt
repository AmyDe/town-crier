package uk.towncrierapp.presentation.designsystem

import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.material3.ColorScheme
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.compositeOver
import androidx.compose.ui.text.TextStyle

/** Town Crier's appearance preference. */
public enum class Appearance {
    System,
    Light,
    Dark,
    OledDark,
}

/**
 * Extended Town Crier tokens with no Material 3 role: the six status colors,
 * the muted amber tint, and the modal scrim. Read via
 * `TownCrierTheme.colors.*` — never construct this directly in feature code.
 */
public data class TownCrierColors(
    val statusPermitted: Color,
    val statusConditions: Color,
    val statusRejected: Color,
    val statusPending: Color,
    val statusWithdrawn: Color,
    val statusAppealed: Color,
    val amberMuted: Color,
    val overlay: Color,
    val textTertiary: Color,
)

private const val ERROR_CONTAINER_ALPHA = 0.12f

private val LocalTownCrierColors = staticCompositionLocalOf { extendedColors(LightPalette) }

/**
 * OLED is a dark sub-variant, not a fourth appearance in its own right: an
 * explicit [Appearance.OledDark] choice always resolves OLED, and a plain
 * [Appearance.Dark] resolves OLED only when the separate `oled` preference
 * (e.g. a "True Black" settings toggle) is set. Never true when not dark.
 */
internal fun resolveIsDark(
    appearance: Appearance,
    systemInDarkTheme: Boolean,
): Boolean =
    when (appearance) {
        Appearance.System -> systemInDarkTheme
        Appearance.Light -> false
        Appearance.Dark, Appearance.OledDark -> true
    }

internal fun resolveIsOled(
    appearance: Appearance,
    oled: Boolean?,
    isDark: Boolean,
): Boolean = isDark && (appearance == Appearance.OledDark || oled == true)

internal fun resolvePalette(
    isDark: Boolean,
    isOled: Boolean,
): TcPalette =
    if (isDark) {
        if (isOled) OledPalette else DarkPalette
    } else {
        LightPalette
    }

// Every role is set, because a role left at its Material default renders purple or pink.
internal fun colorScheme(
    palette: TcPalette,
    isDark: Boolean,
): ColorScheme {
    val amberContainer = palette.amberMuted.compositeOver(palette.surface)
    val errorContainer = palette.statusRejected.copy(alpha = ERROR_CONTAINER_ALPHA).compositeOver(palette.surface)
    val base = if (isDark) darkColorScheme() else lightColorScheme()
    return base
        .copy(
            primary = palette.amber,
            onPrimary = palette.textOnAccent,
            primaryContainer = amberContainer,
            onPrimaryContainer = palette.textPrimary,
            inversePrimary = if (isDark) LightPalette.amberHover else DarkPalette.amber,
            secondary = palette.amber,
            onSecondary = palette.textOnAccent,
            secondaryContainer = amberContainer,
            onSecondaryContainer = palette.textPrimary,
            tertiary = palette.amber,
            onTertiary = palette.textOnAccent,
            tertiaryContainer = amberContainer,
            onTertiaryContainer = palette.textPrimary,
            background = palette.background,
            onBackground = palette.textPrimary,
            surface = palette.surface,
            onSurface = palette.textPrimary,
            surfaceVariant = if (isDark) palette.surfaceElevated else palette.background,
            onSurfaceVariant = palette.textSecondary,
            surfaceTint = palette.surface,
            inverseSurface = palette.textPrimary,
            inverseOnSurface = palette.background,
            error = palette.statusRejected,
            onError = palette.textOnAccent,
            errorContainer = errorContainer,
            onErrorContainer = palette.textPrimary,
            outline = palette.textSecondary,
            outlineVariant = palette.border,
            scrim = palette.overlay,
            surfaceBright = if (isDark) palette.surfaceElevated else palette.surface,
            surfaceDim = palette.background,
            surfaceContainerLowest = if (isDark) palette.background else palette.surface,
            surfaceContainerLow = palette.surfaceElevated,
            surfaceContainer = palette.surface,
            surfaceContainerHigh = palette.surfaceElevated,
            surfaceContainerHighest = palette.surfaceElevated,
        ).withFixedRoles()
}

// The "fixed" roles keep one value across light and dark.
private fun ColorScheme.withFixedRoles(): ColorScheme {
    val container = LightPalette.amberMuted.compositeOver(LightPalette.surface)
    val dim = DarkPalette.amber
    val onFixed = LightPalette.textPrimary
    val onFixedVariant = DarkPalette.textOnAccent
    return copy(
        primaryFixed = container,
        primaryFixedDim = dim,
        onPrimaryFixed = onFixed,
        onPrimaryFixedVariant = onFixedVariant,
        secondaryFixed = container,
        secondaryFixedDim = dim,
        onSecondaryFixed = onFixed,
        onSecondaryFixedVariant = onFixedVariant,
        tertiaryFixed = container,
        tertiaryFixedDim = dim,
        onTertiaryFixed = onFixed,
        onTertiaryFixedVariant = onFixedVariant,
    )
}

internal fun extendedColors(palette: TcPalette): TownCrierColors =
    TownCrierColors(
        statusPermitted = palette.statusPermitted,
        statusConditions = palette.statusConditions,
        statusRejected = palette.statusRejected,
        statusPending = palette.statusPending,
        statusWithdrawn = palette.statusWithdrawn,
        statusAppealed = palette.statusAppealed,
        amberMuted = palette.amberMuted,
        overlay = palette.overlay,
        textTertiary = palette.textTertiary,
    )

/**
 * Town Crier's Material 3 theme, exposing the extended [TownCrierColors]. Dynamic
 * color is off by design: brand colors are pinned, never derived from wallpaper.
 */
@Composable
public fun TownCrierTheme(
    appearance: Appearance = Appearance.System,
    oled: Boolean? = null,
    content: @Composable () -> Unit,
) {
    val isDark = resolveIsDark(appearance, isSystemInDarkTheme())
    val isOled = resolveIsOled(appearance, oled, isDark)
    val palette = resolvePalette(isDark, isOled)

    CompositionLocalProvider(LocalTownCrierColors provides extendedColors(palette)) {
        MaterialTheme(
            colorScheme = colorScheme(palette, isDark),
            typography = TownCrierTypography,
            shapes = TownCrierShapes,
            content = content,
        )
    }
}

/**
 * Mirrors `MaterialTheme.colorScheme`/`.typography` for tokens Material 3 has
 * no slot for: `TownCrierTheme.colors.*` (status colors, amberMuted, overlay),
 * `TownCrierTheme.bodyEmphasis` and `TownCrierTheme.mono`.
 */
public object TownCrierTheme {
    public val colors: TownCrierColors
        @Composable
        get() = LocalTownCrierColors.current

    public val bodyEmphasis: TextStyle
        get() = bodyEmphasisTextStyle

    public val mono: TextStyle
        get() = monoTextStyle
}
