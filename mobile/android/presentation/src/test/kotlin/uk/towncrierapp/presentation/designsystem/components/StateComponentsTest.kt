package uk.towncrierapp.presentation.designsystem.components

import org.junit.jupiter.api.Test
import uk.towncrierapp.domain.auth.DomainError
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class StateComponentsTest {
    @Test
    fun `each kind of error has its own picture`() {
        assertEquals(ErrorGlyph.NO_CONNECTION, errorGlyph(DomainError.NetworkUnavailable))
        assertEquals(ErrorGlyph.SESSION_EXPIRED, errorGlyph(DomainError.SessionExpired))
        assertEquals(ErrorGlyph.SIGN_IN_FAILED, errorGlyph(DomainError.AuthenticationFailed("cancelled")))
        assertEquals(ErrorGlyph.WARNING, errorGlyph(DomainError.ServerError(500, null)))
    }

    @Test
    fun `skeletons do not shimmer once the user removes animations`() {
        assertFalse(showsShimmer(0f))
        assertTrue(showsShimmer(1f))
    }
}
