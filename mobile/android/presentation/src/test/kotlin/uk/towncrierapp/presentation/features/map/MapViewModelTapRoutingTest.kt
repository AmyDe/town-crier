package uk.towncrierapp.presentation.features.map

import kotlinx.coroutines.test.runTest
import org.junit.jupiter.api.extension.ExtendWith
import uk.towncrierapp.domain.applications.FakePlanningApplicationRepository
import uk.towncrierapp.domain.applications.FakeSavedApplicationRepository
import uk.towncrierapp.domain.applications.aPlanningApplication
import uk.towncrierapp.domain.applications.aPlanningApplicationId
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.map.FakeMapPreferencesStore
import uk.towncrierapp.domain.map.aSingleMemberMapCluster
import uk.towncrierapp.domain.map.aStackedMapCluster
import uk.towncrierapp.domain.watchzones.FakeWatchZoneRepository
import uk.towncrierapp.domain.watchzones.aWatchZone
import uk.towncrierapp.presentation.MainDispatcherExtension
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull
import kotlin.test.assertTrue

/**
 * [MapViewModel.onClusterTapped] routing: a single-member cell point-reads
 * and opens the summary sheet; a stacked cell point-reads every member
 * concurrently, all-or-nothing.
 */
@ExtendWith(MainDispatcherExtension::class)
class MapViewModelTapRoutingTest {
    private fun makeSut(
        planningRepository: FakePlanningApplicationRepository = FakePlanningApplicationRepository(),
        watchZoneRepository: FakeWatchZoneRepository = FakeWatchZoneRepository(mutableListOf(aWatchZone())),
    ) = MapViewModel(
        planningRepository,
        watchZoneRepository,
        FakeSavedApplicationRepository(),
        FakeMapPreferencesStore(),
        framingGraceMillis = 0,
    )

    @Test
    fun `tapping a single-member cluster point-reads and opens its summary`() =
        runTest {
            val application = aPlanningApplication(id = aPlanningApplicationId(authority = "42", name = "24/0001"))
            val planningRepository = FakePlanningApplicationRepository().apply { detailResult = application }
            val sut = makeSut(planningRepository = planningRepository)
            val cluster = aSingleMemberMapCluster(member = application.id)

            sut.onClusterTapped(cluster)

            assertEquals(listOf("42" to "24/0001"), planningRepository.detailCalls)
            assertEquals(application, sut.uiState.value.selectedApplication)
        }

    @Test
    fun `a single-member point-read failure opens no summary`() =
        runTest {
            val planningRepository =
                FakePlanningApplicationRepository().apply { detailFailWith = DomainError.NetworkUnavailable }
            val sut = makeSut(planningRepository = planningRepository)

            sut.onClusterTapped(aSingleMemberMapCluster())

            assertNull(sut.uiState.value.selectedApplication)
            assertNull(sut.uiState.value.error)
        }

    @Test
    fun `tapping a stacked cluster point-reads every member concurrently and opens the disambiguation list`() =
        runTest {
            val first = aPlanningApplication(id = aPlanningApplicationId(authority = "42", name = "24/0001"))
            val second = aPlanningApplication(id = aPlanningApplicationId(authority = "42", name = "24/0002"))
            val planningRepository =
                FakePlanningApplicationRepository().apply {
                    detailResults[first.id.value] = first
                    detailResults[second.id.value] = second
                }
            val sut = makeSut(planningRepository = planningRepository)
            val cluster = aStackedMapCluster(members = listOf(first.id, second.id))

            sut.onClusterTapped(cluster)

            assertEquals(listOf(first, second), sut.uiState.value.stackedApplications)
            assertNull(sut.uiState.value.selectedApplication)
        }

    @Test
    fun `a stacked cluster is all-or-nothing — one member failing shows no list and leaves the map untouched`() =
        runTest {
            val ok = aPlanningApplicationId(authority = "42", name = "24/0001")
            val failing = aPlanningApplicationId(authority = "42", name = "24/0002")
            val planningRepository =
                FakePlanningApplicationRepository().apply {
                    detailResults[ok.value] = aPlanningApplication(id = ok)
                    detailFailFor[failing.value] = DomainError.NetworkUnavailable
                }
            val sut = makeSut(planningRepository = planningRepository)
            val cluster = aStackedMapCluster(members = listOf(ok, failing))

            sut.onClusterTapped(cluster)

            assertNull(sut.uiState.value.stackedApplications)
        }
}
