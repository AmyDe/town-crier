package uk.towncrierapp.presentation.maps

import com.google.maps.android.compose.ComposeMapColorScheme
import uk.towncrierapp.presentation.R
import uk.towncrierapp.presentation.designsystem.Appearance
import uk.towncrierapp.presentation.designsystem.colorScheme
import uk.towncrierapp.presentation.designsystem.resolveIsDark
import uk.towncrierapp.presentation.designsystem.resolveIsOled
import uk.towncrierapp.presentation.designsystem.resolvePalette
import java.io.File
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

class MapStyleTest {
    private fun styleFor(
        appearance: Appearance,
        systemInDarkTheme: Boolean,
    ): MapStyle {
        val isDark = resolveIsDark(appearance, systemInDarkTheme)
        val palette = resolvePalette(isDark, resolveIsOled(appearance, null, isDark))
        return mapStyleFor(colorScheme(palette, isDark).background)
    }

    @Test
    fun `the map follows the in-app appearance, not the system theme`() {
        val light = MapStyle(R.raw.map_style_light, ComposeMapColorScheme.LIGHT)
        val dark = MapStyle(R.raw.map_style_dark, ComposeMapColorScheme.DARK)

        assertEquals(light, styleFor(Appearance.Light, systemInDarkTheme = true))
        assertEquals(dark, styleFor(Appearance.Dark, systemInDarkTheme = false))
        assertEquals(dark, styleFor(Appearance.OledDark, systemInDarkTheme = false))
        assertEquals(dark, styleFor(Appearance.System, systemInDarkTheme = true))
    }

    @Test
    fun `neither style shows points of interest`() {
        for (name in listOf("map_style_light", "map_style_dark")) {
            val json = File("src/main/res/raw/$name.json").readText().replace(Regex("\\s"), "")

            assertTrue(
                """{"featureType":"poi","elementType":"labels","stylers":[{"visibility":"off"}]}""" in json,
                name,
            )
            assertTrue("""{"featureType":"poi.business","stylers":[{"visibility":"off"}]}""" in json, name)
        }
    }
}
