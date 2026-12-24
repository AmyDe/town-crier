package uk.towncrierapp.presentation.designsystem

import androidx.compose.ui.unit.Density
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertSame

class ChromeTextScaleTest {
    @Test
    fun `navigation text stops growing at the cap`() {
        val capped = Density(density = 2.75f, fontScale = 2f).forChromeText()

        assertEquals(1.1f, capped.fontScale)
        assertEquals(2.75f, capped.density)
    }

    @Test
    fun `navigation text follows a font size within the cap`() {
        val density = Density(density = 2.75f, fontScale = 1f)

        assertSame(density, density.forChromeText())
    }
}
