package uk.towncrierapp.presentation.designsystem

import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.toArgb
import org.junit.jupiter.api.Test
import java.io.File
import kotlin.test.assertEquals

/** The colour Android paints before Compose does, which the app module has to repeat in XML. */
class WindowColorTest {
    private fun windowBackground(folder: String): String =
        Regex("""<color name="window_background">(#[0-9A-F]{6})</color>""")
            .find(File("../app/src/main/res/$folder/colors.xml").readText())!!
            .groupValues[1]

    private fun Color.hex(): String = "#%06X".format(toArgb() and 0xFFFFFF)

    @Test
    fun `the splash and window backgrounds are the background tokens`() {
        assertEquals(LightPalette.background.hex(), windowBackground("values"))
        assertEquals(DarkPalette.background.hex(), windowBackground("values-night"))
    }
}
