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
    private var reports = 0
    private val opened = mutableListOf<String>()
    private val sut =
        ApplicationDetailViewModel(
            FakePlanningApplicationRepository(),
            FakeSavedApplicationRepository(),
            aPlanningApplication(),
            onPortalOpened = { reports++ },
        )

    @Test
    fun `opening the council portal is reported`() {
        sut.openPortal("https://planning.example.org") { opened.add(it) }

        assertEquals(listOf("https://planning.example.org"), opened)
        assertEquals(1, reports)
    }

    @Test
    fun `a portal that nothing can open is not reported`() {
        sut.openPortal("https://planning.example.org") { false }

        assertEquals(0, reports)
    }
}
