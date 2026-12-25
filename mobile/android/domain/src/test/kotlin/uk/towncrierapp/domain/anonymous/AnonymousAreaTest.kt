package uk.towncrierapp.domain.anonymous

import org.junit.jupiter.api.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith

class AnonymousAreaTest {
    @Test
    fun `a radius outside 100 m to 5 km is refused`() {
        assertFailsWith<IllegalArgumentException> { anAnonymousArea(radiusMetres = 99.0) }
        assertFailsWith<IllegalArgumentException> { anAnonymousArea(radiusMetres = 5_001.0) }
        assertEquals(100.0, anAnonymousArea(radiusMetres = 100.0).radiusMetres)
        assertEquals(5_000.0, anAnonymousArea(radiusMetres = 5_000.0).radiusMetres)
    }

    @Test
    fun `a blank name is refused`() {
        assertFailsWith<IllegalArgumentException> { anAnonymousArea(name = "  ") }
    }
}
