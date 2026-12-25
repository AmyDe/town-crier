package uk.towncrierapp.presentation.features.watchzones

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.launchIn
import kotlinx.coroutines.flow.onEach
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.subscriptions.FeatureGate
import uk.towncrierapp.domain.subscriptions.Quota
import uk.towncrierapp.domain.subscriptions.SubscriptionTier
import uk.towncrierapp.domain.watchzones.WatchZone
import uk.towncrierapp.domain.watchzones.WatchZoneId
import uk.towncrierapp.domain.watchzones.WatchZoneRepository
import uk.towncrierapp.domain.watchzones.WorkTagCatalogRepository

/** Lists the user's watch zones with proactive tier-based gating that follows [tier]. */
public class WatchZoneListViewModel(
    private val repository: WatchZoneRepository,
    private val tier: StateFlow<SubscriptionTier>,
    private val catalogRepository: WorkTagCatalogRepository,
) : ViewModel() {
    private val featureGate: FeatureGate
        get() = FeatureGate(tier.value)

    private val _uiState = MutableStateFlow(WatchZoneListUiState().deriveFromGate())
    public val uiState: StateFlow<WatchZoneListUiState> = _uiState.asStateFlow()

    private var loadJob: Job? = null
    private var catalogJob: Job? = null
    private val deleting = mutableSetOf<WatchZoneId>()

    init {
        tier.onEach { _uiState.update { it.deriveFromGate() } }.launchIn(viewModelScope)
    }

    /** Re-reads the zones, keeping what is on screen until they arrive. */
    public fun load() {
        loadCatalog()
        if (loadJob?.isActive == true) return
        _uiState.update { it.copy(isLoading = true, error = null) }
        loadJob =
            viewModelScope.launch {
                try {
                    // A zone that is being deleted stays off the list until the server answers.
                    val zones = repository.zones().filterNot { it.id in deleting }
                    _uiState.update { it.copy(zones = zones, isLoading = false, hasLoaded = true).deriveFromGate() }
                } catch (e: CancellationException) {
                    throw e
                } catch (e: DomainError) {
                    _uiState.update { it.copy(isLoading = false, hasLoaded = false, error = e) }
                }
            }
    }

    @Suppress("SwallowedException")
    // The filter lines fall back to a count, so the failure is not worth an error on the list.
    private fun loadCatalog() {
        if (catalogJob?.isActive == true) return
        catalogJob =
            viewModelScope.launch {
                try {
                    val catalog = catalogRepository.catalog()
                    _uiState.update { it.copy(catalog = catalog) }
                } catch (e: CancellationException) {
                    throw e
                } catch (e: DomainError) {
                    // Tried again the next time the tab appears.
                }
            }
    }

    /** Asks for confirmation; nothing is sent until [confirmDelete]. */
    public fun requestDelete(zone: WatchZone) {
        if (zone.id in deleting) return
        _uiState.update { it.copy(pendingDelete = zone) }
    }

    public fun cancelDelete() {
        _uiState.update { it.copy(pendingDelete = null) }
    }

    /** Removes the zone at once, putting it back where it was if the server refuses. */
    public fun confirmDelete() {
        val zone = _uiState.value.pendingDelete ?: return
        cancelDelete()
        val index = _uiState.value.zones.indexOfFirst { it.id == zone.id }
        if (index < 0 || !deleting.add(zone.id)) return
        _uiState.update { it.copy(zones = it.zones.without(zone), error = null).deriveFromGate() }
        viewModelScope.launch {
            try {
                repository.delete(zone.id)
            } catch (e: CancellationException) {
                throw e
            } catch (e: DomainError) {
                _uiState.update {
                    val restored = it.zones.without(zone).toMutableList()
                    restored.add(index.coerceAtMost(restored.size), zone)
                    it.copy(zones = restored, error = e).deriveFromGate()
                }
            } finally {
                deleting.remove(zone.id)
            }
        }
    }

    public fun showUpsell() {
        _uiState.update { it.copy(isUpsellShown = true) }
    }

    public fun dismissUpsell() {
        _uiState.update { it.copy(isUpsellShown = false) }
    }

    private fun List<WatchZone>.without(zone: WatchZone) = filterNot { it.id == zone.id }

    private fun WatchZoneListUiState.deriveFromGate(): WatchZoneListUiState =
        copy(
            isPro = featureGate.tier == SubscriptionTier.PRO,
            canAddZone = featureGate.canAdd(Quota.WATCH_ZONES, zones.size),
            showUpgradeBadge = featureGate.shouldShowUpgradeBadge(Quota.WATCH_ZONES, zones.size),
            showsFreeTierUpsell =
                featureGate.tier == SubscriptionTier.FREE &&
                    !featureGate.canAdd(
                        Quota.WATCH_ZONES,
                        zones.size,
                    ),
        )
}
