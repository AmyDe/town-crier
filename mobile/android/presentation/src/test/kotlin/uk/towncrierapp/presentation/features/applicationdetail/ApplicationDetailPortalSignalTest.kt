package uk.towncrierapp.presentation.features.applicationdetail

import org.junit.jupiter.api.Test
import org.junit.jupiter.api.extension.ExtendWith
import uk.towncrierapp.domain.applications.FakePlanningApplicationRepository
import uk.towncrierapp.domain.applications.FakeSavedApplicationRepository
import uk.towncrierapp.domain.applications.aPlanningApplication
import uk.towncrierapp.presentation.MainDispatcherExtension
import kotlin.test.assertEquals

@ExtendWith(MainDispatcherExtension::class)
class ApplicationDetailPortalSignalTest {
    @Test
    fun `opening the council portal is reported`() {
        var reports = 0
        val sut =
            ApplicationDetailViewModel(
                FakePlanningApplicationRepository(),
                FakeSavedApplicationRepository(),
                aPlanningApplication(),
                onPortalOpened = { reports++ },
            )

        sut.portalOpened()

        assertEquals(1, reports)
    }
}
