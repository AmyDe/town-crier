package uk.towncrierapp.presentation.features.settings

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.profile.UserProfileRepository
import java.io.File
import java.io.IOException

/** [file] is a finished export waiting to be shared. */
public data class DataExportUiState(
    val isExporting: Boolean = false,
    val file: File? = null,
    val error: DomainError? = null,
)

/** The GDPR data export: the server's bytes, unmodified, written by [write] to a file to share. */
public class DataExportViewModel(
    private val userProfileRepository: UserProfileRepository,
    private val write: suspend (ByteArray) -> File,
) : ViewModel() {
    private val _uiState = MutableStateFlow(DataExportUiState())
    public val uiState: StateFlow<DataExportUiState> = _uiState.asStateFlow()

    public fun export() {
        if (_uiState.value.isExporting) return
        _uiState.value = DataExportUiState(isExporting = true)
        viewModelScope.launch {
            _uiState.value =
                try {
                    DataExportUiState(file = write(userProfileRepository.exportData()))
                } catch (e: CancellationException) {
                    throw e
                } catch (e: DomainError) {
                    DataExportUiState(error = e)
                } catch (e: IOException) {
                    DataExportUiState(error = DomainError.Unexpected("Export not written", cause = e))
                }
        }
    }

    public fun shareShown() {
        _uiState.update { it.copy(file = null) }
    }

    public fun dismissError() {
        _uiState.update { it.copy(error = null) }
    }
}
