package uk.towncrierapp.presentation.features.watchzones

import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.watchzones.WatchZone
import uk.towncrierapp.presentation.features.ScreenPhase
import uk.towncrierapp.presentation.features.screenPhase

/**
 * `WatchZoneListScreen` state. [canAddZone]/[showUpgradeBadge]/
 * [showsFreeTierUpsell] are derived from the [uk.towncrierapp.domain.subscriptions.FeatureGate]
 * every time [zones] changes, so the Screen renders as a pure function of
 * this one snapshot.
 */
public data class WatchZoneListUiState(
    val zones: List<WatchZone> = emptyList(),
    val isLoading: Boolean = true,
    val error: DomainError? = null,
    val canAddZone: Boolean = true,
    val showUpgradeBadge: Boolean = false,
    val showsFreeTierUpsell: Boolean = false,
    val hasLoaded: Boolean = false,
) {
    public val phase: ScreenPhase get() = screenPhase(zones.isNotEmpty(), isLoading && !hasLoaded, error)
}
