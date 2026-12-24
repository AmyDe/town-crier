package uk.towncrierapp.presentation.appearance

import kotlinx.coroutines.test.runTest
import org.junit.jupiter.api.Test
import uk.towncrierapp.domain.settings.AppearancePreference
import uk.towncrierapp.domain.settings.FakeAppearanceStore
import uk.towncrierapp.presentation.designsystem.Appearance
import java.io.IOException
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class AppearanceLoadTest {
    private val store = FakeAppearanceStore()
    private val sut = AppearanceCoordinator(store)

    @Test
    fun `the appearance is not loaded until the store has been read`() =
        runTest {
            store.stored = AppearancePreference.DARK
            assertFalse(sut.isLoaded.value)

            sut.load()

            assertTrue(sut.isLoaded.value)
            assertEquals(Appearance.Dark, sut.appearance.value)
        }

    @Test
    fun `a read that fails still releases the splash screen, in the system appearance`() =
        runTest {
            store.readFailsWith = IOException("unreadable")

            sut.load()

            assertTrue(sut.isLoaded.value)
            assertEquals(Appearance.System, sut.appearance.value)
        }
}
