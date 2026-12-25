package uk.towncrierapp.presentation.features.applicationdetail

import kotlinx.coroutines.test.runTest
import org.junit.jupiter.api.Test
import org.junit.jupiter.api.extension.ExtendWith
import uk.towncrierapp.domain.anonymous.FakePublicApplicationRepository
import uk.towncrierapp.domain.applications.aLocalAuthority
import uk.towncrierapp.domain.applications.aPlanningApplication
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.presentation.MainDispatcherExtension
import kotlin.test.assertEquals
import kotlin.test.assertNotNull

@ExtendWith(MainDispatcherExtension::class)
class ApplicationDetailAnonymousTest {
    private val repository = FakePublicApplicationRepository()
    private val row = aPlanningApplication(authority = aLocalAuthority(slug = "camden"))

    private fun viewModel() = ApplicationDetailViewModel.anonymous(repository, row, newLinkCode = { "abc123" })

    @Test
    fun `shows the row at once, without Save and with a share link`() {
        val state = viewModel().uiState.value

        assertEquals(row, state.application)
        assertEquals(false, state.canSave)
        assertNotNull(viewModel().makeShareLink())
    }

    @Test
    fun `refreshes by slug and reference`() =
        runTest {
            val fresh = row.copy(description = "Fresh")
            repository.bySlugResults[row.id.name] = fresh
            val sut = viewModel()

            sut.refresh()

            assertEquals(listOf("camden" to row.id.name), repository.bySlugCalls)
            assertEquals(fresh, sut.uiState.value.application)
        }

    @Test
    fun `a failed refresh is silent`() =
        runTest {
            repository.failWith = DomainError.NetworkUnavailable
            val sut = viewModel()

            sut.refresh()

            assertEquals(row, sut.uiState.value.application)
            assertEquals(null, sut.uiState.value.error)
        }

    @Test
    fun `with no slug nothing is read`() =
        runTest {
            val sut =
                ApplicationDetailViewModel.anonymous(repository, row.copy(authority = aLocalAuthority(slug = null)))

            sut.refresh()

            assertEquals(emptyList(), repository.bySlugCalls)
        }

    @Test
    fun `saving does nothing`() =
        runTest {
            val sut = viewModel()

            sut.checkSavedState()
            sut.toggleSave()

            assertEquals(false, sut.uiState.value.isSaved)
        }
}
