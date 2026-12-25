package uk.towncrierapp.presentation.session

import androidx.lifecycle.ViewModelProvider
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import kotlinx.coroutines.test.runTest
import org.junit.jupiter.api.Test
import org.junit.jupiter.api.extension.ExtendWith
import uk.towncrierapp.domain.anonymous.FakeAnonymousAreaRepository
import uk.towncrierapp.domain.anonymous.FakePublicApplicationRepository
import uk.towncrierapp.domain.anonymous.anAnonymousArea
import uk.towncrierapp.domain.auth.anAuthSession
import uk.towncrierapp.presentation.MainDispatcherExtension
import uk.towncrierapp.presentation.features.anonymous.AnonymousApplicationListViewModel
import kotlin.test.assertEquals
import kotlin.test.assertNotSame
import kotlin.test.assertSame

@ExtendWith(MainDispatcherExtension::class)
class SignedOutViewModelsTest {
    private val harness = SessionHarness()
    private val areas = FakeAnonymousAreaRepository(anAnonymousArea())
    private val applications = FakePublicApplicationRepository()

    /** [entry] stands for a back-stack entry, which has a new id in every new shell. */
    private fun list(entry: String): AnonymousApplicationListViewModel {
        val factory = viewModelFactory { initializer { AnonymousApplicationListViewModel(applications, areas) } }
        return ViewModelProvider
            .create(harness.controller.signedOutViewModels, factory)[entry, AnonymousApplicationListViewModel::class]
    }

    @Test
    fun `after sign-in and sign-out a new area is read once`() =
        runTest {
            harness.controller.restore()
            list("first").load()
            harness.controller.signedIn(anAuthSession())
            harness.controller.signedOut(harness.account)
            areas.clear()
            applications.nearbyCalls.clear()

            areas.save(anAnonymousArea(name = "CB1 2AD", radiusMetres = 500.0))
            list("second").load()

            assertEquals(1, applications.nearbyCalls.size)
        }

    @Test
    fun `sign-in ends the signed-out ViewModels`() =
        runTest {
            harness.controller.restore()
            val before = list("entry")

            harness.controller.signedIn(anAuthSession())

            assertNotSame(before, list("entry"))
        }

    @Test
    fun `activity recreation keeps the signed-out ViewModels and finishing drops them`() =
        runTest {
            harness.controller.restore()
            val hosts = ActivityHosts(harness.controller::releaseViewModels)
            val before = list("entry")
            hosts.attach("activity")

            hosts.detach("activity", isFinishing = false)
            assertSame(before, list("entry"))

            hosts.attach("recreated")
            hosts.detach("recreated", isFinishing = true)
            assertNotSame(before, list("entry"))
        }
}
