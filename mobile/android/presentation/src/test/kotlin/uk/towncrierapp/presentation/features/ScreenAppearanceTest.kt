package uk.towncrierapp.presentation.features

import org.junit.jupiter.api.Test
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class ScreenAppearanceTest {
    @Test
    fun `every return to a screen is a new appearance`() {
        val appearance = ScreenAppearance()
        assertTrue(appearance.appear())

        appearance.disappear(isChangingConfigurations = false)

        assertTrue(appearance.appear())
    }

    @Test
    fun `a rotation or theme change is not a new appearance`() {
        val appearance = ScreenAppearance()
        appearance.appear()

        appearance.disappear(isChangingConfigurations = true)

        assertFalse(appearance.appear())
    }
}
