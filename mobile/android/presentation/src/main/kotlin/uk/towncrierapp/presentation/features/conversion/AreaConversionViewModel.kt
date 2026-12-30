package uk.towncrierapp.presentation.features.conversion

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
import uk.towncrierapp.domain.watchzones.WatchZone
import uk.towncrierapp.domain.watchzones.WatchZoneId
import uk.towncrierapp.domain.watchzones.WatchZoneRepository
import java.util.UUID
import kotlin.math.abs

private const val SAME_RADIUS_METRES = 1.0

public data class AreaConversionUiState(
    /** The area saved before signing in, while it is not yet a watch zone. */
    val area: AnonymousArea? = null,
    val isSheetShown: Boolean = false,
    val isRowHidden: Boolean = false,
    val isConfirmingDiscard: Boolean = false,
    val isSaving: Boolean = false,
    val error: DomainError? = null,
    // Differs for each failure, so that a repeat of the same error is still announced.
    val failureCount: Int = 0,
    /** Counts the zones this has created, so that a list of zones knows to read again. */
    val addedCount: Int = 0,
    /** The plan allows no more zones, and the plans have not been shown yet. */
    val isPlanRefused: Boolean = false,
) {
    public val showsRow: Boolean get() = area != null && !isRowHidden
}

/**
 * Turns the area a user saved before signing in into a watch zone. A zone is created only by [add], and the area
 * is removed only once a zone for it exists.
 */
public class AreaConversionViewModel(
    private val areas: AnonymousAreaRepository,
    private val zones: WatchZoneRepository,
    private val newId: () -> String = { UUID.randomUUID().toString() },
) : ViewModel() {
    private val _uiState = MutableStateFlow(AreaConversionUiState())
    public val uiState: StateFlow<AreaConversionUiState> = _uiState.asStateFlow()

    init {
        viewModelScope.launch {
            areas.area.collect { area ->
                _uiState.update { it.copy(area = area, isSheetShown = it.isSheetShown && area != null) }
            }
        }
    }

    public fun offerAfterOnboarding() {
        viewModelScope.launch {
            val area = areas.area.first() ?: return@launch
            _uiState.update { it.copy(area = area, isSheetShown = true) }
        }
    }

    public fun openSheet() {
        _uiState.update { it.copy(isSheetShown = it.area != null) }
    }

    public fun closeSheet() {
        _uiState.update { it.copy(isSheetShown = false, error = null) }
    }

    public fun add() {
        val area = _uiState.value.area ?: return
        if (_uiState.value.isSaving) return
        _uiState.update { it.copy(isSaving = true, error = null) }
        viewModelScope.launch {
            try {
                zones.create(
                    WatchZone(
                        id = WatchZoneId(newId()),
                        name = area.name,
                        centre = area.centre,
                        radiusMetres = area.radiusMetres,
                    ),
                )
                areas.clear()
                _uiState.update { it.copy(isSaving = false, isSheetShown = false, addedCount = it.addedCount + 1) }
            } catch (e: CancellationException) {
                throw e
            } catch (e: DomainError) {
                _uiState.update { it.failed(e) }
            }
        }
    }

    public fun onPlansShown() {
        _uiState.update { it.copy(isPlanRefused = false) }
    }

    public fun requestDiscard() {
        _uiState.update { it.copy(isConfirmingDiscard = true) }
    }

    /** Hides the row for as long as this account's screens live. */
    public fun keepForLater() {
        _uiState.update { it.copy(isConfirmingDiscard = false, isRowHidden = true) }
    }

    public fun discard() {
        _uiState.update { it.copy(isConfirmingDiscard = false) }
        viewModelScope.launch { areas.clear() }
    }

    /** Removes the area if [serverZones] already holds it, as after a save whose answer was lost. */
    public fun removeIfAlreadyAZone(serverZones: List<WatchZone>) {
        viewModelScope.launch {
            val area = areas.area.first() ?: return@launch
            if (serverZones.any { it.covers(area) }) areas.clear()
        }
    }

    private fun WatchZone.covers(area: AnonymousArea): Boolean =
        abs(radiusMetres - area.radiusMetres) < SAME_RADIUS_METRES && area.isCentredAt(centre)
}

private fun AreaConversionUiState.failed(failure: DomainError): AreaConversionUiState =
    if (failure is DomainError.InsufficientEntitlement) {
        copy(isSaving = false, isPlanRefused = true)
    } else {
        copy(isSaving = false, error = failure, failureCount = failureCount + 1)
    }
