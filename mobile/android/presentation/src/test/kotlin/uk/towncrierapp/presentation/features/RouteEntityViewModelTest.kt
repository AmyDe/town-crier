package uk.towncrierapp.presentation.features

import org.junit.jupiter.api.Test
import org.junit.jupiter.api.extension.ExtendWith
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.presentation.MainDispatcherExtension
import kotlin.test.assertEquals
import kotlin.test.assertNull

@ExtendWith(MainDispatcherExtension::class)
class RouteEntityViewModelTest {
    private var fetches = 0
    private var failure: DomainError? = null

    private fun makeSut(held: String?) =
        RouteEntityViewModel(held) {
            fetches++
            failure?.let { throw it }
            "fetched"
        }

    @Test
    fun `an entity already held is shown without a fetch`() {
        val sut = makeSut("held")

        assertEquals("held", sut.uiState.value.entity)
        assertEquals(ScreenPhase.Content, sut.uiState.value.phase)
        assertEquals(0, fetches)
    }

    @Test
    fun `a restored route with only an id loads the entity`() {
        val sut = makeSut(null)

        assertEquals("fetched", sut.uiState.value.entity)
        assertEquals(ScreenPhase.Content, sut.uiState.value.phase)
    }

    @Test
    fun `a restored route that cannot load shows the error, and a retry loads it`() {
        failure = DomainError.NetworkUnavailable
        val sut = makeSut(null)
        assertNull(sut.uiState.value.entity)
        assertEquals(ScreenPhase.Failed(DomainError.NetworkUnavailable), sut.uiState.value.phase)

        failure = null
        sut.load()

        assertEquals("fetched", sut.uiState.value.entity)
    }
}
