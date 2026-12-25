package uk.towncrierapp.presentation.features.anonymous

import androidx.lifecycle.SavedStateHandle
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import uk.towncrierapp.domain.anonymous.AnonymousArea
import uk.towncrierapp.domain.anonymous.AnonymousAreaRepository
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.watchzones.Coordinate
import uk.towncrierapp.domain.watchzones.Postcode
import uk.towncrierapp.domain.watchzones.PostcodeGeocoder

private const val NAME_KEY = "name"
private const val POSTCODE_INPUT_KEY = "postcodeInput"
private const val RADIUS_KEY = "radiusMetres"
private const val FOUND_POSTCODE_KEY = "foundPostcode"
private const val LATITUDE_KEY = "latitude"
private const val LONGITUDE_KEY = "longitude"

public data class AnonymousZoneEditorUiState(
    val name: String = "",
    val postcodeInput: String = "",
    val radiusMetres: Float = AnonymousArea.MIN_RADIUS_METRES.toFloat(),
    /** `null` until the stored area is read. */
    val centre: Coordinate? = null,
    val isLookingUp: Boolean = false,
    val isSaved: Boolean = false,
    val error: DomainError? = null,
    // Differs for each failure, so that a repeat of the same error is still announced.
    val failureCount: Int = 0,
) {
    public val canSave: Boolean get() = centre != null && name.isNotBlank() && !isLookingUp
}

/** Edits the one stored area. A looked-up postcode moves it only when the edit is saved. */
public class AnonymousZoneEditorViewModel(
    private val geocoder: PostcodeGeocoder,
    private val areas: AnonymousAreaRepository,
    private val savedState: SavedStateHandle,
) : ViewModel() {
    private val _uiState = MutableStateFlow(AnonymousZoneEditorUiState())
    public val uiState: StateFlow<AnonymousZoneEditorUiState> = _uiState.asStateFlow()

    private var stored: AnonymousArea? = null

    init {
        viewModelScope.launch {
            val area = areas.area.first() ?: return@launch
            stored = area
            _uiState.value =
                AnonymousZoneEditorUiState(
                    name = savedState[NAME_KEY] ?: area.name,
                    postcodeInput = savedState[POSTCODE_INPUT_KEY] ?: "",
                    radiusMetres = savedState[RADIUS_KEY] ?: area.radiusMetres.toFloat(),
                    centre = foundCentre() ?: area.centre,
                )
        }
    }

    public fun onNameChange(name: String) {
        savedState[NAME_KEY] = name
        _uiState.update { it.copy(name = name) }
    }

    public fun onPostcodeChange(input: String) {
        savedState[POSTCODE_INPUT_KEY] = input
        _uiState.update { it.copy(postcodeInput = input, error = null) }
    }

    public fun onRadiusChange(metres: Float) {
        savedState[RADIUS_KEY] = metres
        _uiState.update { it.copy(radiusMetres = metres) }
    }

    public fun lookUp() {
        val input = _uiState.value.postcodeInput
        if (_uiState.value.isLookingUp) return
        val postcode = Postcode.parse(input)
        if (postcode == null) {
            _uiState.update { it.failed(DomainError.InvalidPostcode(input)) }
            return
        }
        _uiState.update { it.copy(isLookingUp = true, error = null) }
        viewModelScope.launch {
            try {
                val centre = geocoder.geocode(postcode.value)
                savedState[FOUND_POSTCODE_KEY] = postcode.value
                savedState[LATITUDE_KEY] = centre.latitude
                savedState[LONGITUDE_KEY] = centre.longitude
                _uiState.update { it.copy(centre = centre, isLookingUp = false) }
                if (_uiState.value.name.isBlank()) onNameChange(postcode.value)
            } catch (e: CancellationException) {
                throw e
            } catch (e: DomainError) {
                _uiState.update { it.failed(e).copy(isLookingUp = false) }
            }
        }
    }

    public fun save() {
        val state = _uiState.value
        val area = stored ?: return
        val centre = state.centre ?: return
        if (!state.canSave) return
        viewModelScope.launch {
            areas.save(
                area.copy(
                    name = state.name.trim(),
                    postcode = savedState.get<String>(FOUND_POSTCODE_KEY)?.let(Postcode::parse) ?: area.postcode,
                    centre = centre,
                    radiusMetres = state.radiusMetres.toDouble(),
                ),
            )
            _uiState.update { it.copy(isSaved = true) }
        }
    }

    private fun foundCentre(): Coordinate? {
        val latitude = savedState.get<Double>(LATITUDE_KEY) ?: return null
        val longitude = savedState.get<Double>(LONGITUDE_KEY) ?: return null
        return Coordinate(latitude, longitude)
    }
}

private fun AnonymousZoneEditorUiState.failed(error: DomainError): AnonymousZoneEditorUiState =
    copy(error = error, failureCount = failureCount + 1)
