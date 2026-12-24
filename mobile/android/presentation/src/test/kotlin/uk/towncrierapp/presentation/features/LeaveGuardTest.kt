package uk.towncrierapp.presentation.features

import org.junit.jupiter.api.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class LeaveGuardTest {
    private val sut = LeaveGuard()
    private val asked = mutableListOf<String>()

    @Test
    fun `nothing is intercepted until a screen holds the guard, or after it lets go`() {
        assertFalse(sut.intercept())
        val release = sut.hold { asked += "editor" }
        assertTrue(sut.intercept())

        release()

        assertFalse(sut.intercept())
        assertEquals(listOf("editor"), asked)
    }

    @Test
    fun `a screen that leaves late does not release the guard of the one that replaced it`() {
        val releaseOld = sut.hold { asked += "old" }
        sut.hold { asked += "new" }

        releaseOld()

        assertTrue(sut.intercept())
        assertEquals(listOf("new"), asked)
    }
}
