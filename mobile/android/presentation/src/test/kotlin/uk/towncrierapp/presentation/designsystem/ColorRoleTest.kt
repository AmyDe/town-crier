package uk.towncrierapp.presentation.designsystem

import androidx.compose.material3.ColorScheme
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.compositeOver
import androidx.compose.ui.graphics.luminance
import org.junit.jupiter.api.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

private const val MINIMUM_TEXT_CONTRAST = 4.5f

/** Every colour role the library declares, by name, so that a role added by a new version is seen. */
private fun ColorScheme.roles(): Map<String, Long> =
    ColorScheme::class.java.declaredFields
        .filter { it.type == Long::class.javaPrimitiveType }
        .associate { field ->
            field.isAccessible = true
            field.name to field.getLong(this)
        }

private fun contrast(
    foreground: Color,
    background: Color,
): Float {
    val a = foreground.compositeOver(background).luminance() + 0.05f
    val b = background.luminance() + 0.05f
    return maxOf(a, b) / minOf(a, b)
}

private val textPairs: List<Pair<String, (ColorScheme) -> Pair<Color, Color>>> =
    listOf(
        "primary" to { s -> s.onPrimary to s.primary },
        "primaryContainer" to { s -> s.onPrimaryContainer to s.primaryContainer },
        "secondary" to { s -> s.onSecondary to s.secondary },
        "secondaryContainer" to { s -> s.onSecondaryContainer to s.secondaryContainer },
        "tertiary" to { s -> s.onTertiary to s.tertiary },
        "tertiaryContainer" to { s -> s.onTertiaryContainer to s.tertiaryContainer },
        "background" to { s -> s.onBackground to s.background },
        "surface" to { s -> s.onSurface to s.surface },
        "surfaceVariant" to { s -> s.onSurfaceVariant to s.surfaceVariant },
        "surfaceContainerHighest" to { s -> s.onSurfaceVariant to s.surfaceContainerHighest },
        "surfaceContainerLow" to { s -> s.onSurfaceVariant to s.surfaceContainerLow },
        "surfaceContainer" to { s -> s.onSurfaceVariant to s.surfaceContainer },
        "inverseSurface" to { s -> s.inverseOnSurface to s.inverseSurface },
        "inversePrimary" to { s -> s.inversePrimary to s.inverseSurface },
        "error" to { s -> s.onError to s.error },
        "errorContainer" to { s -> s.onErrorContainer to s.errorContainer },
        "primaryFixed" to { s -> s.onPrimaryFixed to s.primaryFixed },
        "primaryFixedDim" to { s -> s.onPrimaryFixedVariant to s.primaryFixedDim },
        "secondaryFixed" to { s -> s.onSecondaryFixed to s.secondaryFixed },
        "secondaryFixedDim" to { s -> s.onSecondaryFixedVariant to s.secondaryFixedDim },
        "tertiaryFixed" to { s -> s.onTertiaryFixed to s.tertiaryFixed },
        "tertiaryFixedDim" to { s -> s.onTertiaryFixedVariant to s.tertiaryFixedDim },
    )

class ColorRoleTest {
    private val schemes =
        mapOf(
            "light" to (colorScheme(LightPalette, isDark = false) to lightColorScheme()),
            "dark" to (colorScheme(DarkPalette, isDark = true) to darkColorScheme()),
            "OLED" to (colorScheme(OledPalette, isDark = true) to darkColorScheme()),
        )

    @Test
    fun `no colour role keeps its Material baseline value`() {
        val kept =
            schemes.flatMap { (mode, pair) ->
                val (ours, baseline) = pair
                val defaults = baseline.roles()
                ours.roles().filter { (role, value) -> defaults.getValue(role) == value }.map { "$mode ${it.key}" }
            }

        assertEquals(emptyList(), kept)
    }

    @Test
    fun `the role list is read from the library`() {
        assertTrue(lightColorScheme().roles().keys.containsAll(listOf("primary", "surfaceContainer", "scrim")))
    }

    @Test
    fun `every role that carries text is readable on its container`() {
        val unreadable =
            schemes.flatMap { (mode, pair) ->
                textPairs.mapNotNull { (name, colors) ->
                    val (foreground, background) = colors(pair.first)
                    val ratio = contrast(foreground, background)
                    "$mode $name $ratio".takeIf { ratio < MINIMUM_TEXT_CONTRAST }
                }
            }

        assertEquals(emptyList(), unreadable)
    }

    @Test
    fun `OLED draws the page true black`() {
        val scheme = schemes.getValue("OLED").first

        assertEquals(Color.Black, scheme.background)
        assertEquals(Color.Black, scheme.surfaceDim)
        assertEquals(Color.Black, scheme.surfaceContainerLowest)
    }
}
