package uk.towncrierapp.presentation.features.anonymous

import androidx.lifecycle.SavedStateHandle
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import uk.towncrierapp.domain.anonymous.AnonymousArea
import uk.towncrierapp.domain.anonymous.AnonymousAreaRepository
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.watchzones.Coordinate
import uk.towncrierapp.domain.watchzones.Postcode
import uk.towncrierapp.domain.watchzones.PostcodeGeocoder
import java.util.UUID

private const val POSTCODE_KEY = "postcode"
private const val RADIUS_KEY = "radiusMetres"
private const val DEFAULT_RADIUS_METRES = 2_000f
private const val PREVIEW_DELAY_MILLIS = 500L

public data class AnonymousPostcodeUiState(
    val postcode: String = "",
    val radiusMetres: Float = DEFAULT_RADIUS_METRES,
    val preview: Coordinate? = null,
    val isSubmitting: Boolean = false,
    val error: DomainError? = null,
    // Differs for each failure, so that a repeat of the same error is still announced.
    val failureCount: Int = 0,
) {
    public val canSubmit: Boolean get() = postcode.isNotEmpty() && !isSubmitting
}

/** Postcode entry for a signed-out user: a success replaces the stored area, which is what leaves this screen. */
public class AnonymousPostcodeViewModel(
    private val geocoder: PostcodeGeocoder,
    private val areas: AnonymousAreaRepository,
    private val savedState: SavedStateHandle,
    private val newId: () -> String = { UUID.randomUUID().toString() },
) : ViewModel() {
    private val _uiState =
        MutableStateFlow(
            AnonymousPostcodeUiState(
                postcode = savedState[POSTCODE_KEY] ?: "",
                radiusMetres = savedState[RADIUS_KEY] ?: DEFAULT_RADIUS_METRES,
            ),
        )
    public val uiState: StateFlow<AnonymousPostcodeUiState> = _uiState.asStateFlow()

    private var previewed: Pair<Postcode, Coordinate>? = null
    private var previewJob: Job? = null

    init {
        schedulePreview()
    }

    public fun onPostcodeChange(input: String) {
        savedState[POSTCODE_KEY] = input
        _uiState.update { it.copy(postcode = input, error = null) }
        schedulePreview()
    }

    public fun onRadiusChange(metres: Float) {
        savedState[RADIUS_KEY] = metres
        _uiState.update { it.copy(radiusMetres = metres) }
    }

    public fun submit() {
        val state = _uiState.value
        if (!state.canSubmit) return
        val postcode = Postcode.parse(state.postcode)
        if (postcode == null) {
            _uiState.update { it.failed(DomainError.InvalidPostcode(state.postcode)) }
            return
        }
        _uiState.update { it.copy(isSubmitting = true, error = null) }
        viewModelScope.launch {
            try {
                val centre = previewed?.takeIf { it.first == postcode }?.second ?: geocoder.geocode(postcode.value)
                areas.save(
                    AnonymousArea(
                        id = newId(),
                        name = postcode.value,
                        postcode = postcode,
                        centre = centre,
                        radiusMetres = _uiState.value.radiusMetres.toDouble(),
                    ),
                )
                _uiState.update { it.copy(isSubmitting = false) }
            } catch (e: CancellationException) {
                throw e
            } catch (e: DomainError) {
                _uiState.update { it.failed(e).copy(isSubmitting = false) }
            }
        }
    }

    // A failure here says nothing: the user may still be typing, and Continue reports its own.
    @Suppress("SwallowedException")
    private fun schedulePreview() {
        previewJob?.cancel()
        val postcode = Postcode.parse(_uiState.value.postcode)
        if (postcode == null) {
            previewed = null
            _uiState.update { it.copy(preview = null) }
            return
        }
        if (previewed?.first == postcode) return
        previewJob =
            viewModelScope.launch {
                delay(PREVIEW_DELAY_MILLIS)
                val centre =
                    try {
                        geocoder.geocode(postcode.value)
                    } catch (e: CancellationException) {
                        throw e
                    } catch (e: DomainError) {
                        null
                    }
                previewed = centre?.let { postcode to it }
                _uiState.update { it.copy(preview = centre) }
            }
    }
}

private fun AnonymousPostcodeUiState.failed(error: DomainError): AnonymousPostcodeUiState =
    copy(error = error, failureCount = failureCount + 1)
