package uk.towncrierapp.presentation.features.settings

import kotlinx.coroutines.CompletableDeferred
import org.junit.jupiter.api.Test
import org.junit.jupiter.api.extension.ExtendWith
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.profile.FakeUserProfileRepository
import uk.towncrierapp.presentation.MainDispatcherExtension
import java.io.File
import java.io.IOException
import kotlin.test.assertContentEquals
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertIs
import kotlin.test.assertNull
import kotlin.test.assertTrue

@ExtendWith(MainDispatcherExtension::class)
class DataExportViewModelTest {
    private val exportFile = File("export.json")
    private val written = mutableListOf<ByteArray>()

    private fun makeSut(
        repository: FakeUserProfileRepository = FakeUserProfileRepository(),
        write: suspend (ByteArray) -> File = {
            written += it
            exportFile
        },
    ) = DataExportViewModel(repository, write)

    @Test
    fun `export writes the server bytes unmodified and offers the file`() {
        val bytes = """{"profile":{}}""".toByteArray()
        val sut = makeSut(FakeUserProfileRepository(exportDataResult = Result.success(bytes)))

        sut.export()

        assertContentEquals(bytes, written.single())
        assertEquals(exportFile, sut.uiState.value.file)
        assertFalse(sut.uiState.value.isExporting)
    }

    @Test
    fun `a failed export says why and offers no file`() {
        val repository = FakeUserProfileRepository(exportDataResult = Result.failure(DomainError.NetworkUnavailable))
        val sut = makeSut(repository)

        sut.export()

        assertEquals(DomainError.NetworkUnavailable, sut.uiState.value.error)
        assertNull(sut.uiState.value.file)
        assertFalse(sut.uiState.value.isExporting)
    }

    @Test
    fun `a file that cannot be written is reported as a failed export`() {
        val sut = makeSut(write = { throw IOException("disk full") })

        sut.export()

        assertIs<DomainError.Unexpected>(sut.uiState.value.error)
        assertFalse(sut.uiState.value.isExporting)
    }

    @Test
    fun `a second tap while an export is running is ignored`() {
        val gate = CompletableDeferred<File>()
        val repository = FakeUserProfileRepository()
        val sut = makeSut(repository) { gate.await() }

        sut.export()
        sut.export()

        assertTrue(sut.uiState.value.isExporting)
        assertEquals(1, repository.exportDataCalls.size)
    }

    @Test
    fun `the file and the error are each cleared once shown`() {
        val repository = FakeUserProfileRepository()
        val sut = makeSut(repository)
        sut.export()
        sut.shareShown()
        assertNull(sut.uiState.value.file)

        repository.exportDataResult = Result.failure(DomainError.NetworkUnavailable)
        sut.export()
        sut.dismissError()

        assertNull(sut.uiState.value.error)
    }
}
