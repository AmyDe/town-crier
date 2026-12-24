package uk.towncrierapp.presentation.session

import org.junit.jupiter.api.Test
import kotlin.test.assertEquals

class ActivityHostsTest {
    private var releases = 0
    private val hosts = ActivityHosts { releases++ }
    private val old = Any()
    private val relaunched = Any()

    @Test
    fun `an old activity finishing after its replacement attached releases nothing`() {
        hosts.attach(old)
        hosts.attach(relaunched)

        hosts.detach(old, isFinishing = true)

        assertEquals(0, releases)
    }

    @Test
    fun `the only activity finishing releases`() {
        hosts.attach(old)

        hosts.detach(old, isFinishing = true)

        assertEquals(1, releases)
    }

    @Test
    fun `an activity destroyed to be recreated releases nothing`() {
        hosts.attach(old)

        hosts.detach(old, isFinishing = false)

        assertEquals(0, releases)
    }

    @Test
    fun `a replacement releases when it finishes in turn`() {
        hosts.attach(old)
        hosts.attach(relaunched)
        hosts.detach(old, isFinishing = true)

        hosts.detach(relaunched, isFinishing = true)

        assertEquals(1, releases)
    }
}
