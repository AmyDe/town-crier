package uk.towncrierapp.presentation.features.map

import uk.towncrierapp.domain.applications.ApplicationStatus
import uk.towncrierapp.domain.applications.PlanningApplication
import uk.towncrierapp.domain.applications.PlanningApplicationId
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.map.MapCluster
import uk.towncrierapp.domain.map.ZoneArea
import uk.towncrierapp.domain.map.area
import uk.towncrierapp.domain.map.framingKey
import uk.towncrierapp.domain.watchzones.Coordinate
import uk.towncrierapp.domain.watchzones.WatchZone
import uk.towncrierapp.presentation.features.ScreenPhase
import uk.towncrierapp.presentation.features.screenPhase

// What the map shows someone with no watch zone: central London, as on iOS.
private val DEFAULT_AREA = ZoneArea(Coordinate(51.5074, -0.1278), radiusMetres = 2_000.0)

/** A tapped [cluster] that could not be read, kept so that the tap can be made again. */
public data class TapFailure(
    val cluster: MapCluster,
    val error: DomainError,
)

/** A bookmark change that failed after its sheet closed. [wasSaved] is what the bookmark went back to. */
public data class SaveFailure(
    val applicationId: PlanningApplicationId,
    val wasSaved: Boolean,
    val error: DomainError,
)

/**
 * `MapScreen` state.
 *
 * [stackedApplications] is non-null only while the list for an unsplittable
 * cluster is showing; it and the summary sheet ([selectedApplication]) are
 * never both open. [zoomTarget] is a one-shot request to zoom in on a tapped
 * bubble. A failed zone read and a failed pin fetch are held apart, so that each is retried as itself.
 */
public data class MapUiState(
    val zones: List<WatchZone> = emptyList(),
    val selectedZone: WatchZone? = null,
    val selectedStatusFilter: ApplicationStatus? = null,
    val clusters: List<MapCluster> = emptyList(),
    val isLoading: Boolean = true,
    val loadHasBeenSlow: Boolean = false,
    val hasLoaded: Boolean = false,
    val zonesError: DomainError? = null,
    val pinsError: DomainError? = null,
    val selectedApplication: PlanningApplication? = null,
    val savedApplicationIds: Set<PlanningApplicationId> = emptySet(),
    val stackedApplications: List<PlanningApplication>? = null,
    val zoomTarget: Coordinate? = null,
    val tapFailure: TapFailure? = null,
    val saveError: DomainError? = null,
    val closedSaveFailure: SaveFailure? = null,
) {
    val error: DomainError? get() = zonesError ?: pinsError

    /** The map itself is the content: it stays up once there is a zone to show, whatever a later fetch does. */
    public val phase: ScreenPhase get() = screenPhase(hasLoaded && selectedZone != null, isLoading, error)

    /** The ground the camera frames and the map outlines. */
    public val area: ZoneArea get() = selectedZone?.area ?: DEFAULT_AREA

    /** The camera frames [area] again only when this changes. */
    public val framingKey: String get() = selectedZone?.framingKey ?: "default"

    public val isSelectedApplicationSaved: Boolean get() = selectedApplication?.id in savedApplicationIds

    /** Only once a zone has loaded, so a filter that returns zero clusters doesn't make the chips vanish. */
    public val showStatusFilters: Boolean get() = hasLoaded && selectedZone != null

    public val showZonePicker: Boolean get() = zones.size > 1

    public val showsLargeZoneLoadingMessage: Boolean get() = loadHasBeenSlow && selectedZone?.isLarge == true
}
