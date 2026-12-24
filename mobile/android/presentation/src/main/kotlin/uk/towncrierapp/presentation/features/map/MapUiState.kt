package uk.towncrierapp.presentation.features.map

import uk.towncrierapp.domain.applications.ApplicationStatus
import uk.towncrierapp.domain.applications.PlanningApplication
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.map.MapCluster
import uk.towncrierapp.domain.map.MapViewport
import uk.towncrierapp.domain.watchzones.WatchZone
import uk.towncrierapp.presentation.features.ScreenPhase
import uk.towncrierapp.presentation.features.screenPhase

/**
 * `MapScreen` state.
 *
 * [stackedApplications] is non-null only while the disambiguation list for an
 * unsplittable cluster is showing — the summary sheet
 * ([selectedApplication]) and the list are never both open (setting one
 * clears the other, see [MapViewModel]). [pendingCameraTarget] is a one-shot
 * effect the Screen reconciles by moving the `GoogleMap` camera and calling
 * [MapViewModel.consumeCameraTarget] — set by a zone switch (seeded
 * whole-zone framing) or a splittable-bubble tap (client-side zoom-in, no
 * server round-trip).
 */
public data class MapUiState(
    val zones: List<WatchZone> = emptyList(),
    val selectedZone: WatchZone? = null,
    val selectedStatusFilter: ApplicationStatus? = null,
    val clusters: List<MapCluster> = emptyList(),
    val isLoading: Boolean = true,
    val loadHasBeenSlow: Boolean = false,
    val hasLoaded: Boolean = false,
    val error: DomainError? = null,
    val selectedApplication: PlanningApplication? = null,
    val isSelectedApplicationSaved: Boolean = false,
    val stackedApplications: List<PlanningApplication>? = null,
    val pendingCameraTarget: MapViewport? = null,
) {
    /** The map itself is the content: it stays up once there is a zone to show, whatever a later fetch does. */
    public val phase: ScreenPhase get() = screenPhase(hasLoaded && selectedZone != null, isLoading, error)

    /** Only once a zone has loaded, so a filter that returns zero clusters doesn't make the chips vanish. */
    public val showStatusFilters: Boolean get() = hasLoaded && error == null && selectedZone != null

    public val showZonePicker: Boolean get() = zones.size > 1

    public val showsLargeZoneLoadingMessage: Boolean get() = loadHasBeenSlow && selectedZone?.isLarge == true

    public val isEmpty: Boolean
        get() = hasLoaded && clusters.isEmpty() && error == null && !isLoading && !loadHasBeenSlow
}
