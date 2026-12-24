package uk.towncrierapp.presentation.features.watchzones

import kotlinx.coroutines.flow.MutableStateFlow
import org.junit.jupiter.api.Test
import org.junit.jupiter.api.extension.ExtendWith
import uk.towncrierapp.domain.subscriptions.SubscriptionTier
import uk.towncrierapp.domain.watchzones.FakePostcodeGeocoder
import uk.towncrierapp.domain.watchzones.FakeWatchZoneRepository
import uk.towncrierapp.domain.watchzones.FakeWorkTagCatalogRepository
import uk.towncrierapp.domain.watchzones.WatchZone
import uk.towncrierapp.domain.watchzones.aCoordinate
import uk.towncrierapp.domain.watchzones.aWatchZone
import uk.towncrierapp.presentation.MainDispatcherExtension
import kotlin.test.assertFalse
import kotlin.test.assertTrue

@ExtendWith(MainDispatcherExtension::class)
class WatchZoneEditorUnsavedChangesTest {
    private fun editor(editing: WatchZone? = null) =
        WatchZoneEditorViewModel(
            FakePostcodeGeocoder(Result.success(aCoordinate())),
            FakeWatchZoneRepository(),
            MutableStateFlow(SubscriptionTier.FREE),
            editing,
            catalogRepository = FakeWorkTagCatalogRepository(),
        )

    @Test
    fun `an untouched editor has nothing to lose`() {
        assertFalse(editor().uiState.value.hasUnsavedChanges)
        assertFalse(editor(aWatchZone()).uiState.value.hasUnsavedChanges)
    }

    @Test
    fun `typing a postcode in a new zone is a change that can be lost`() {
        val sut = editor()

        sut.updatePostcode("CB1 2AD")

        assertTrue(sut.uiState.value.hasUnsavedChanges)
    }

    @Test
    fun `each edit of an existing zone counts, and undoing it does not`() {
        val zone = aWatchZone(name = "Home")
        val sut = editor(zone)

        sut.updateName("Office")
        assertTrue(sut.uiState.value.hasUnsavedChanges)
        sut.updateName("Home")
        assertFalse(sut.uiState.value.hasUnsavedChanges)

        sut.updateRadius(sut.uiState.value.radiusMetres + 100f)
        assertTrue(sut.uiState.value.hasUnsavedChanges)
    }

    @Test
    fun `changing an alert switch is a change that can be lost`() {
        val sut = editor(aWatchZone())

        sut.updatePushEnabled(!sut.uiState.value.pushEnabled)

        assertTrue(sut.uiState.value.hasUnsavedChanges)
    }
}
