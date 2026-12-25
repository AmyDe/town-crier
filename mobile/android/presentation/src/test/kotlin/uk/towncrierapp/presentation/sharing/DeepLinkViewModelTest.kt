package uk.towncrierapp.presentation.sharing

import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.test.runTest
import org.junit.jupiter.api.extension.ExtendWith
import uk.towncrierapp.domain.applications.FakePlanningApplicationRepository
import uk.towncrierapp.domain.applications.PlanningApplicationId
import uk.towncrierapp.domain.applications.aPlanningApplication
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.presentation.MainDispatcherExtension
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertIs
import kotlin.test.assertNull
import kotlin.test.assertTrue

/**
 * Resolves a parsed [DeepLink] into a navigable [DeepLinkResolution] — the
 * legacy `/applications/{uid}` shape via the authed by-id read, the public
 * `/a/{slug}/{ref}` share shape via the anonymous by-slug read, and the bare
 * `/applications` shape with no fetch at all. Only the by-id path fires the
 * review-prompt `openedAlert` signal — arriving via a share link deliberately
 * does not (GH#782, iOS parity).
 */
@ExtendWith(MainDispatcherExtension::class)
class DeepLinkViewModelTest {
    @Test
    fun `resolving ApplicationsList surfaces ShowApplicationsList with no fetch`() =
        runTest {
            val repository = FakePlanningApplicationRepository()
            val viewModel = DeepLinkViewModel(repository)

            viewModel.resolve(DeepLink.ApplicationsList)

            assertEquals(DeepLinkResolution.ShowApplicationsList, viewModel.uiState.value.resolution)
            assertTrue(repository.detailCalls.isEmpty())
            assertTrue(repository.detailBySlugCalls.isEmpty())
        }

    @Test
    fun `resolving ApplicationDetail fetches by id and surfaces ShowApplication`() =
        runTest {
            val application = aPlanningApplication()
            val repository = FakePlanningApplicationRepository().apply { detailResult = application }
            val viewModel = DeepLinkViewModel(repository)

            viewModel.resolve(DeepLink.ApplicationDetail(PlanningApplicationId(authority = "42", name = "24/0001")))

            val resolution = assertIs<DeepLinkResolution.ShowApplication>(viewModel.uiState.value.resolution)
            assertEquals(application, resolution.application)
            assertEquals(listOf("42" to "24/0001"), repository.detailCalls)
        }

    @Test
    fun `resolving ApplicationDetail fires the openedAlert callback`() =
        runTest {
            val repository = FakePlanningApplicationRepository()
            var openedAlertCalls = 0
            val viewModel = DeepLinkViewModel(repository, onOpenedAlert = { openedAlertCalls++ })

            viewModel.resolve(DeepLink.ApplicationDetail(PlanningApplicationId(authority = "42", name = "24/0001")))

            assertEquals(1, openedAlertCalls)
        }

    @Test
    fun `resolving ShareApplication fetches by slug and surfaces ShowApplication`() =
        runTest {
            val application = aPlanningApplication()
            val repository = FakePlanningApplicationRepository().apply { detailBySlugResult = application }
            val viewModel = DeepLinkViewModel(repository)

            viewModel.resolve(DeepLink.ShareApplication(authoritySlug = "camden", ref = "24/0001"))

            val resolution = assertIs<DeepLinkResolution.ShowApplication>(viewModel.uiState.value.resolution)
            assertEquals(application, resolution.application)
            assertEquals(listOf("camden" to "24/0001"), repository.detailBySlugCalls)
        }

    @Test
    fun `resolving ShareApplication does NOT fire the openedAlert callback`() =
        runTest {
            val repository = FakePlanningApplicationRepository()
            var openedAlertCalls = 0
            val viewModel = DeepLinkViewModel(repository, onOpenedAlert = { openedAlertCalls++ })

            viewModel.resolve(DeepLink.ShareApplication(authoritySlug = "camden", ref = "24/0001"))

            assertEquals(0, openedAlertCalls)
        }

    @Test
    fun `a failed by-slug resolution surfaces the error, not a resolution`() =
        runTest {
            val repository = FakePlanningApplicationRepository().apply { detailBySlugFailWith = DomainError.NotFound }
            val viewModel = DeepLinkViewModel(repository)

            viewModel.resolve(DeepLink.ShareApplication(authoritySlug = "unknown-slug", ref = "24/0001"))

            assertNull(viewModel.uiState.value.resolution)
            assertEquals(DomainError.NotFound, viewModel.uiState.value.error)
        }

    @Test
    fun `consumeResolution clears the resolution once dispatched`() =
        runTest {
            val repository = FakePlanningApplicationRepository()
            val viewModel = DeepLinkViewModel(repository)
            viewModel.resolve(DeepLink.ApplicationsList)

            viewModel.consumeResolution()

            assertNull(viewModel.uiState.value.resolution)
        }

    @Test
    fun `a second link abandons the one still loading`() =
        runTest {
            val gate = CompletableDeferred<Unit>()
            val repository = FakePlanningApplicationRepository()
            repository.beforeDetail = { gate.await() }
            val viewModel = DeepLinkViewModel(repository)
            viewModel.resolve(DeepLink.ApplicationDetail(PlanningApplicationId(authority = "42", name = "24/0001")))

            viewModel.resolve(DeepLink.ApplicationsList)
            gate.complete(Unit)

            assertEquals(DeepLinkResolution.ShowApplicationsList, viewModel.uiState.value.resolution)
        }

    @Test
    fun `dismissing a link failure clears it`() =
        runTest {
            val repository = FakePlanningApplicationRepository().apply { detailBySlugFailWith = DomainError.NotFound }
            val viewModel = DeepLinkViewModel(repository)
            viewModel.resolve(DeepLink.ShareApplication(authoritySlug = "camden", ref = "24/0001"))

            viewModel.consumeError()

            assertNull(viewModel.uiState.value.error)
        }

    private val alert = DeepLink.Alert(PlanningApplicationId(authority = "9001", name = "24/0001"))

    @Test
    fun `a tapped alert opens the detail, records openedAlert, then marks it read`() =
        runTest {
            val events = mutableListOf<String>()
            val repository = FakePlanningApplicationRepository()
            val viewModel =
                DeepLinkViewModel(
                    repository,
                    onOpenedAlert = { events += "openedAlert" },
                    markRead = { events += "markRead ${it.authority}/${it.name}" },
                )

            viewModel.resolve(alert)

            assertEquals(listOf("9001" to "24/0001"), repository.detailCalls)
            assertIs<DeepLinkResolution.ShowApplication>(viewModel.uiState.value.resolution)
            assertEquals(listOf("openedAlert", "markRead 9001/24/0001"), events)
        }

    @Test
    fun `an App Link to an application marks nothing read`() =
        runTest {
            val marked = mutableListOf<PlanningApplicationId>()
            val viewModel = DeepLinkViewModel(FakePlanningApplicationRepository(), markRead = { marked += it })

            viewModel.resolve(DeepLink.ApplicationDetail(alert.id))

            assertTrue(marked.isEmpty())
        }

    @Test
    fun `a tapped alert whose detail does not load is still marked read`() =
        runTest {
            val marked = mutableListOf<PlanningApplicationId>()
            var openedAlertCalls = 0
            val repository =
                FakePlanningApplicationRepository().apply {
                    detailFailWith = DomainError.NetworkUnavailable
                }
            val viewModel =
                DeepLinkViewModel(repository, onOpenedAlert = { openedAlertCalls++ }, markRead = { marked += it })

            viewModel.resolve(alert)

            assertEquals(DomainError.NetworkUnavailable, viewModel.uiState.value.error)
            assertEquals(listOf(alert.id), marked)
            assertEquals(0, openedAlertCalls)
        }

    @Test
    fun `a failed mark-read changes nothing on screen`() =
        runTest {
            val viewModel =
                DeepLinkViewModel(
                    FakePlanningApplicationRepository(),
                    markRead = { throw DomainError.NetworkUnavailable },
                )

            viewModel.resolve(alert)

            assertNull(viewModel.uiState.value.error)
        }

    @Test
    fun `a tap opens the alert once, and never from a recreated or Recents launch`() {
        val extras = mapOf("applicationRef" to "24/0001", "authorityId" to "9001")

        assertEquals(alert, tapToOpen(extras, isRecreation = false, isFromRecents = false))
        assertNull(tapToOpen(extras, isRecreation = true, isFromRecents = false))
        assertNull(tapToOpen(extras, isRecreation = false, isFromRecents = true))
        assertNull(tapToOpen(mapOf("kind" to "digest"), isRecreation = false, isFromRecents = false))
    }
}
