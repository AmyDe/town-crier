package uk.towncrierapp.presentation.features.settings

import androidx.lifecycle.ViewModel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.profile.UserProfileRepository
import java.io.File

public data class DataExportUiState(
    val isExporting: Boolean = false,
    val file: File? = null,
    val error: DomainError? = null,
)

public class DataExportViewModel(
    private val userProfileRepository: UserProfileRepository,
    private val write: suspend (ByteArray) -> File,
) : ViewModel() {
    private val _uiState = MutableStateFlow(DataExportUiState())
    public val uiState: StateFlow<DataExportUiState> = _uiState.asStateFlow()

    public fun export() {}

    public fun shareShown() {}

    public fun dismissError() {}
}
