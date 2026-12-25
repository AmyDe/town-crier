package uk.towncrierapp.presentation.features.anonymous

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Job
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import uk.towncrierapp.domain.anonymous.AnonymousArea
import uk.towncrierapp.domain.anonymous.AnonymousAreaRepository
import uk.towncrierapp.domain.anonymous.PublicApplicationRepository
import uk.towncrierapp.domain.anonymous.PublicCluster
import uk.towncrierapp.domain.applications.PlanningApplication
import uk.towncrierapp.domain.applications.PlanningApplicationId
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.map.MapViewport
import uk.towncrierapp.domain.map.ZoneArea
import uk.towncrierapp.domain.map.zoom
import uk.towncrierapp.domain.watchzones.Coordinate
import uk.towncrierapp.presentation.maps.LatestRequest
import uk.towncrierapp.presentation.maps.isSameAs

private const val CAMERA_DEBOUNCE_MILLIS = 250L
private const val FRAMING_GRACE_MILLIS = 1_000L

public data class AnonymousMapUiState(
    val area: ZoneArea? = null,
    val clusters: List<PublicCluster> = emptyList(),
    val isLoading: Boolean = true,
    val error: DomainError? = null,
    val selectedApplication: PlanningApplication? = null,
    val stackedApplications: List<PlanningApplication>? = null,
    val zoomTarget: Coordinate? = null,
) {
    /** The camera frames the area again only when this changes. */
    public val framingKey: String get() = area?.let { "${it.centre}|${it.radiusMetres}" } ?: ""
}

/** The signed-out Map tab: the clusters in view around the stored area, whose circle panning never moves. */
@Suppress("TooManyFunctions") // One per screen event.
public class AnonymousMapViewModel(
    private val repository: PublicApplicationRepository,
    private val areas: AnonymousAreaRepository,
) : ViewModel() {
    private val _uiState = MutableStateFlow(AnonymousMapUiState())
    public val uiState: StateFlow<AnonymousMapUiState> = _uiState.asStateFlow()

    private val requests =
        LatestRequest<Pair<ZoneArea, MapViewport>>(viewModelScope) { (area, mine), (otherArea, theirs) ->
            area == otherArea && mine.zoom == theirs.zoom && mine.isSameAs(theirs)
        }
    private var readJob: Job? = null
    private var viewport: MapViewport? = null

    /**
     * The screen calls this as it appears, so nothing is fetched while it is away. A changed area is framed and
     * read; otherwise what was last looked at is fetched again, unless a fetch is already on its way.
     */
    public fun load() {
        viewModelScope.launch {
            val area = areas.area.first() ?: return@launch
            if (!adopt(area) && !requests.isFetching) retry()
        }
    }

    public fun retry() {
        viewport?.let { fetch(it) }
    }

    public fun onCameraIdle(viewport: MapViewport) {
        val area = _uiState.value.area ?: return
        if (!requests.isLatest(area to viewport)) fetch(viewport, CAMERA_DEBOUNCE_MILLIS)
    }

    /** A stacked cell opens its list and a single pin its summary. Any other bubble sets a zoom target. */
    public fun onClusterTapped(cell: PublicCluster) {
        val cluster = cell.cluster
        when {
            cluster.isStacked -> openStack(cell)
            cluster.isSingleMember -> open(cell)
            else -> _uiState.update { it.copy(zoomTarget = cluster.coordinate) }
        }
    }

    public fun consumeZoomTarget() {
        _uiState.update { it.copy(zoomTarget = null) }
    }

    public fun selectFromStack(application: PlanningApplication) {
        _uiState.update { it.copy(stackedApplications = null, selectedApplication = application) }
    }

    public fun dismissSheet() {
        readJob?.cancel()
        _uiState.update { it.copy(selectedApplication = null, stackedApplications = null) }
    }

    /** Closes the summary and returns its application, for the detail screen to open. */
    public fun takeSelectionForDetail(): PlanningApplication? =
        _uiState.value.selectedApplication.also { dismissSheet() }

    private fun adopt(area: AnonymousArea): Boolean {
        val shown = _uiState.value.area
        val next = ZoneArea(area.centre, area.radiusMetres)
        if (shown == next) return false
        if (shown != null) dismissSheet()
        // Pins of the old area would be wrong ones, and would hide a failure to read the new one.
        _uiState.update { it.copy(area = next, clusters = emptyList(), isLoading = true, error = null) }
        // Stands in for the camera's report of the new framing, which replaces it, in case none comes.
        fetch(next.framing, FRAMING_GRACE_MILLIS)
        return true
    }

    private fun fetch(
        viewport: MapViewport,
        debounceMillis: Long = 0,
    ) {
        val area = _uiState.value.area ?: return
        this.viewport = viewport
        requests.send(area to viewport, debounceMillis) { show(area, viewport) }
    }

    private suspend fun show(
        area: ZoneArea,
        viewport: MapViewport,
    ): Boolean {
        _uiState.update { it.copy(isLoading = true, error = null) }
        return try {
            val clusters = repository.clusters(area.centre, area.radiusMetres, viewport, viewport.zoom)
            _uiState.update { it.copy(clusters = clusters, isLoading = false) }
            true
        } catch (e: CancellationException) {
            throw e
        } catch (e: DomainError) {
            // Pins already on the map stay, with nothing said.
            _uiState.update { it.copy(isLoading = false, error = e.takeIf { _ -> it.clusters.isEmpty() }) }
            false
        }
    }

    private fun open(cell: PublicCluster) {
        val member = cell.cluster.member ?: return
        val slug = cell.slugs[member] ?: return
        read { select -> select(repository.bySlug(slug, member.name)) }
    }

    // All or nothing: a partial list would misrepresent what is at the location.
    private fun openStack(cell: PublicCluster) {
        val members = cell.cluster.members.map { it to (cell.slugs[it] ?: return) }
        read {
            val applications = readAll(members)
            _uiState.update { it.copy(stackedApplications = applications) }
        }
    }

    private suspend fun readAll(members: List<Pair<PlanningApplicationId, String>>): List<PlanningApplication> =
        coroutineScope {
            members.map { (id, slug) -> async { repository.bySlug(slug, id.name) } }.awaitAll()
        }

    @Suppress("SwallowedException") // A tap that cannot be read does nothing.
    private fun read(block: suspend ((PlanningApplication) -> Unit) -> Unit) {
        readJob?.cancel()
        readJob =
            viewModelScope.launch {
                try {
                    block { application -> _uiState.update { it.copy(selectedApplication = application) } }
                } catch (e: CancellationException) {
                    throw e
                } catch (e: DomainError) {
                    // Nothing to show.
                }
            }
    }
}
