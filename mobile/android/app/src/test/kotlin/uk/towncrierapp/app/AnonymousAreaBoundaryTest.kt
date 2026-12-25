package uk.towncrierapp.app

import kotlinx.coroutines.flow.first
import kotlinx.coroutines.test.runTest
import org.junit.jupiter.api.Test
import org.junit.jupiter.api.io.TempDir
import uk.towncrierapp.domain.anonymous.anAnonymousArea
import uk.towncrierapp.domain.auth.anAuthSession
import uk.towncrierapp.presentation.session.SessionState
import java.io.File
import kotlin.test.assertEquals
import kotlin.test.assertNull

class AnonymousAreaBoundaryTest {
    @TempDir
    lateinit var directory: File

    private val graph by lazy { testAppGraph(directory) }
    private val areas by lazy { graph.anonymous.areaRepository }

    @Test
    fun `a signed-out start keeps the stored area`() =
        runTest {
            areas.save(anAnonymousArea())

            graph.sessionController.restore()

            assertEquals(SessionState.SignedOut, graph.sessionController.state.value)
            assertEquals(anAnonymousArea(), areas.area.first())
        }

    @Test
    fun `signing in keeps the area for onboarding to read`() =
        runTest {
            areas.save(anAnonymousArea())

            graph.sessionController.signedIn(anAuthSession())

            assertEquals(anAnonymousArea(), areas.area.first())
        }

    @Test
    fun `signing out, as account deletion does, clears the area`() =
        runTest {
            graph.sessionController.signedIn(anAuthSession())
            areas.save(anAnonymousArea())
            val signedIn = graph.sessionController.state.value as SessionState.SignedIn

            graph.sessionController.signedOut(signedIn.account)

            assertNull(areas.area.first())
        }
}
