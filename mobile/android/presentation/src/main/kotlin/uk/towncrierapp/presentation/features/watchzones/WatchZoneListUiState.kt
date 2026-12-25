package uk.towncrierapp.presentation.features.watchzones

import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.watchzones.WatchZone
import uk.towncrierapp.domain.watchzones.WorkTagCatalog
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
    val isPro: Boolean = false,
    // The zone whose delete waits for the user to confirm it.
    val pendingDelete: WatchZone? = null,
    val isUpsellShown: Boolean = false,
    // Null until it loads, and after a first load that failed.
    val catalog: WorkTagCatalog? = null,
) {
    public val phase: ScreenPhase get() = screenPhase(zones.isNotEmpty(), isLoading && !hasLoaded, error)

    /** The trade filter line under [zone]'s name, or `null` when the zone has no filter. */
    public fun tradeFilterLine(zone: WatchZone): TradeFilterLine? {
        if (zone.workTags.isEmpty() && zone.workTagGroups.isEmpty()) return null
        return TradeFilterLine(workFilterSummary(catalog, zone.workTags, zone.workTagGroups), isOff = !isPro)
    }
}

/** [isOff] marks a stored filter the user's tier does not apply. */
public data class TradeFilterLine(
    val summary: WorkFilterSummary,
    val isOff: Boolean,
)
