package uk.towncrierapp.presentation.sharing

import kotlinx.coroutines.test.runTest
import org.junit.jupiter.api.Test
import org.junit.jupiter.api.extension.ExtendWith
import uk.towncrierapp.domain.anonymous.FakePublicApplicationRepository
import uk.towncrierapp.domain.applications.FakePlanningApplicationRepository
import uk.towncrierapp.domain.applications.FakeSavedApplicationRepository
import uk.towncrierapp.domain.applications.PlanningApplicationId
import uk.towncrierapp.domain.applications.aLocalAuthority
import uk.towncrierapp.domain.applications.aPlanningApplication
import uk.towncrierapp.presentation.MainDispatcherExtension
import uk.towncrierapp.presentation.features.applicationdetail.ApplicationDetailViewModel
import uk.towncrierapp.presentation.session.AccountEntities
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertIs
import kotlin.test.assertTrue

/** How often one open of an application reads it, from the link or row to the detail's refresh. */
@ExtendWith(MainDispatcherExtension::class)
class LinkedApplicationReadTest {
    private val application = aPlanningApplication(authority = aLocalAuthority(slug = "camden"))
    private val repository = FakePlanningApplicationRepository().apply { detailResult = application }
    private val entities = AccountEntities()
    private val markedRead = mutableListOf<PlanningApplicationId>()

    private fun open(link: DeepLink): ApplicationDetailViewModel {
        val links = DeepLinkViewModel(repository, markRead = { markedRead += it })
        links.resolve(link)
        val resolution = assertIs<DeepLinkResolution.ShowApplication>(links.uiState.value.resolution)
        entities.remember(resolution.application, justRead = resolution.isCurrent)
        return detail()
    }

    private fun detail() =
        ApplicationDetailViewModel(
            repository,
            FakeSavedApplicationRepository(),
            application,
            isCurrent = entities.takeJustRead(application.id),
        )

    @Test
    fun `an alert reads once and marks read once, and a return reads again`() =
        runTest {
            val sut = open(DeepLink.Alert(application.id))

            sut.refresh()

            assertEquals(1, repository.detailCalls.size)
            assertEquals(listOf(application.id), markedRead)

            sut.refresh()

            assertEquals(2, repository.detailCalls.size)
            assertEquals(1, markedRead.size)
        }

    @Test
    fun `an id link reads once`() =
        runTest {
            open(DeepLink.ApplicationDetail(application.id)).refresh()

            assertEquals(1, repository.detailCalls.size)
        }

    @Test
    fun `a share link still sends the by-id read`() =
        runTest {
            repository.detailBySlugResult = application

            open(DeepLink.ShareApplication(authoritySlug = "camden", ref = application.id.name)).refresh()

            assertEquals(1, repository.detailBySlugCalls.size)
            assertEquals(listOf(application.id.authority to application.id.name), repository.detailCalls)
        }

    @Test
    fun `the just-read mark serves one detail, and a row tap clears it`() {
        entities.remember(application, justRead = true)
        assertTrue(entities.takeJustRead(application.id))
        assertFalse(entities.takeJustRead(application.id))

        entities.remember(application, justRead = true)
        entities.remember(application)
        assertFalse(entities.takeJustRead(application.id))
    }

    @Test
    fun `a signed-out share link does not read again until a return`() =
        runTest {
            val public = FakePublicApplicationRepository()
            public.bySlugResults[application.id.name] = application
            val sut = ApplicationDetailViewModel.anonymous(public, application, isCurrent = true)

            sut.refresh()
            assertEquals(0, public.bySlugCalls.size)

            sut.refresh()
            assertEquals(1, public.bySlugCalls.size)
        }
}
