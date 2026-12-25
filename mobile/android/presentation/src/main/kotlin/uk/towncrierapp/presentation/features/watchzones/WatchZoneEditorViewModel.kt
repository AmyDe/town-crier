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
import uk.towncrierapp.domain.subscriptions.Entitlement
import uk.towncrierapp.domain.subscriptions.SubscriptionTier
import uk.towncrierapp.domain.watchzones.Postcode
import uk.towncrierapp.domain.watchzones.PostcodeGeocoder
import uk.towncrierapp.domain.watchzones.WatchZone
import uk.towncrierapp.domain.watchzones.WatchZoneBoundary
import uk.towncrierapp.domain.watchzones.WatchZoneId
import uk.towncrierapp.domain.watchzones.WatchZoneLimits
import uk.towncrierapp.domain.watchzones.WatchZoneRepository
import uk.towncrierapp.domain.watchzones.WorkFilterUpdate
import uk.towncrierapp.domain.watchzones.WorkTagCatalog
import uk.towncrierapp.domain.watchzones.WorkTagCatalogRepository
import java.util.UUID

/**
 * Drives create/edit of a single watch zone: postcode geocoding, tier-based
 * radius limits, custom shapes, the Pro trade filter, and the two instant-alert toggles.
 */
@Suppress("TooManyFunctions")
// One function per independent editor interaction.
public class WatchZoneEditorViewModel(
    private val geocoder: PostcodeGeocoder,
    private val repository: WatchZoneRepository,
    private val tier: StateFlow<SubscriptionTier>,
    private val editingZone: WatchZone? = null,
    private val catalogRepository: WorkTagCatalogRepository,
    private val onPlanRefusal: () -> Unit = {},
) : ViewModel() {
    private val limits: WatchZoneLimits
        get() = WatchZoneLimits(tier.value)

    private val _uiState = MutableStateFlow(initialEditorState(tier.value, limits, editingZone))
    public val uiState: StateFlow<WatchZoneEditorUiState> = _uiState.asStateFlow()

    private var catalogJob: Job? = null

    init {
        tier.onEach { value -> _uiState.update { it.withTier(value) } }.launchIn(viewModelScope)
        loadCatalog()
    }

    public fun updateName(value: String) {
        _uiState.update { it.copy(name = value).withSaveEnabled() }
    }

    public fun updatePostcode(value: String) {
        _uiState.update { it.copy(postcode = value) }
    }

    public fun updateRadius(value: Float) {
        _uiState.update {
            it.copy(radiusMetres = value)
        }
    }

    public fun updatePushEnabled(value: Boolean) {
        _uiState.update { it.copy(pushEnabled = value) }
    }

    public fun updateEmailInstantEnabled(value: Boolean) {
        _uiState.update { it.copy(emailInstantEnabled = value) }
    }

    /** Shows the upsell for a locked instant-alert toggle. */
    public fun requestInstantAlertUpgrade() {
        _uiState.update { it.copy(upsell = EditorUpsell.INSTANT_ALERTS) }
    }

    public fun dismissUpsell() {
        _uiState.update { it.copy(upsell = null) }
    }

    /**
     * The single entry point for shape and drawing interactions. A locked shape ignores them all.
     */
    public fun onShapeEvent(event: WatchZoneShapeEvent) {
        _uiState.update { state ->
            if (state.isShapeLocked) return@update state
            val drawn =
                state
                    .withPolygonDrawing(
                        state.toPolygonDrawingState().applyShapeEvent(event, limits.allowsCustomBoundary),
                    ).withSaveEnabled()
            // Only this event judges the shape, and a repeat leaves the same message in place.
            if (event == WatchZoneShapeEvent.FirstVertexTapped && drawn.boundaryError != null) {
                drawn.copy(failureCount = drawn.failureCount + 1)
            } else {
                drawn
            }
        }
    }

    public fun onWorkFilterEvent(event: WorkFilterEvent) {
        when (event) {
            WorkFilterEvent.RowClicked -> openWorkTagPicker()
            WorkFilterEvent.PickerClosed -> updateWorkFilter { it.copy(isPickerShown = false) }
            is WorkFilterEvent.GroupToggled -> updateSelection { toggleGroup(event.key) }
            is WorkFilterEvent.TagToggled -> updateSelection { toggleTag(event.key, it) }
            WorkFilterEvent.Cleared -> updateSelection { WorkTagSelection() }
        }
    }

    private fun updateWorkFilter(change: (WorkFilterState) -> WorkFilterState) {
        _uiState.update { it.copy(workFilter = change(it.workFilter)) }
    }

    private fun updateSelection(change: WorkTagSelection.(WorkTagCatalog?) -> WorkTagSelection) {
        updateWorkFilter { it.copy(selection = it.selection.change(it.catalog)) }
    }

    private fun openWorkTagPicker() {
        val filter = _uiState.value.workFilter
        if (filter.isLocked) return
        when (filter.catalogState) {
            is WorkTagCatalogState.Loaded -> {
                updateWorkFilter { it.copy(isPickerShown = true) }
            }

            WorkTagCatalogState.Failed -> {
                updateWorkFilter { it.copy(catalogState = WorkTagCatalogState.Loading) }
                loadCatalog(thenOpenPicker = true)
            }

            WorkTagCatalogState.Loading -> {}
        }
    }

    @Suppress("SwallowedException")
    // The row says "Unavailable" and a tap tries again; the cause makes no difference to the user.
    private fun loadCatalog(
        bypassCache: Boolean = false,
        thenOpenPicker: Boolean = false,
    ) {
        catalogJob?.cancel()
        catalogJob =
            viewModelScope.launch {
                try {
                    val catalog = catalogRepository.catalog(bypassCache)
                    updateWorkFilter {
                        it.copy(
                            catalogState = WorkTagCatalogState.Loaded(catalog),
                            isPickerShown = it.isPickerShown || (thenOpenPicker && it.isPro),
                        )
                    }
                } catch (e: CancellationException) {
                    throw e
                } catch (e: DomainError) {
                    updateWorkFilter { it.copy(catalogState = WorkTagCatalogState.Failed, isPickerShown = false) }
                }
            }
    }

    public fun submitPostcode() {
        val raw = _uiState.value.postcode
        val postcode = Postcode.parse(raw)
        if (postcode == null) {
            _uiState.update { it.failed(DomainError.InvalidPostcode(raw)) }
            return
        }
        viewModelScope.launch {
            _uiState.update { it.copy(isLoading = true, error = null) }
            try {
                val coordinate = geocoder.geocode(postcode.value)
                _uiState.update {
                    it
                        .copy(
                            geocodedCoordinate = coordinate,
                            isLoading = false,
                            name = it.name.ifBlank { postcode.value },
                        ).withSaveEnabled()
                }
            } catch (e: CancellationException) {
                throw e
            } catch (e: DomainError) {
                _uiState.update { it.failed(e).copy(isLoading = false) }
            }
        }
    }

    /**
     * Persists the zone. A zone-quota refusal shows the upsell; any other failure shows in the banner. Both leave
     * the editor open with its input. A call while a save is in flight, or after one succeeded, does nothing.
     */
    public fun save() {
        val state = _uiState.value
        if (state.isSaving) return
        val zone = zoneToSave(state) ?: return
        val workFilter = state.workFilterUpdate()
        _uiState.update { it.copy(isSaving = true, error = null) }
        viewModelScope.launch {
            try {
                persist(zone.withWorkFilter(workFilter, stored = editingZone), workFilter)
                _uiState.update { it.copy(saveCompleted = true) }
            } catch (e: CancellationException) {
                throw e
            } catch (e: DomainError.WorkTagsOutOfDate) {
                _uiState.update { it.failed(e).copy(isSaving = false) }
                loadCatalog(bypassCache = true)
            } catch (e: DomainError.CustomShapeRequiresPaidPlan) {
                _uiState.update { it.withSaveFailure(e).copy(isSaving = false) }
                onPlanRefusal()
            } catch (e: DomainError.InsufficientEntitlement) {
                _uiState.update { it.withSaveFailure(e).copy(isSaving = false) }
                onPlanRefusal()
            } catch (e: DomainError) {
                _uiState.update { it.withSaveFailure(e).copy(isSaving = false) }
            }
        }
    }

    // Null when there is nothing to send yet, or when the drawn shape is refused.
    private fun zoneToSave(state: WatchZoneEditorUiState): WatchZone? {
        val coordinate = state.geocodedCoordinate ?: return null
        val base =
            WatchZone(
                id = editingZone?.id ?: WatchZoneId(UUID.randomUUID().toString()),
                name = state.name.trim(),
                centre = coordinate,
                radiusMetres = limits.clampRadius(state.radiusMetres.toDouble()),
                authorityId = editingZone?.authorityId ?: 0,
                pushEnabled = state.pushEnabled,
                emailInstantEnabled = state.emailInstantEnabled,
            )
        // A locked shape goes back exactly as the server sent it, centre and radius included.
        if (editingZone != null && state.isShapeLocked) {
            return base.copy(radiusMetres = editingZone.radiusMetres, boundary = editingZone.boundary)
        }
        return when (val shape = state.resolveShapeForSave()) {
            ShapeForSave.Circle -> {
                base
            }

            // A drawn shape isn't clamped to the tier's radius cap: the server decides on `boundary_too_large`.
            is ShapeForSave.Custom -> {
                base.copy(
                    centre = shape.boundary.centroid,
                    radiusMetres = shape.boundary.enclosingRadiusMetres,
                    boundary = shape.boundary,
                )
            }

            ShapeForSave.NotReady -> {
                null
            }

            is ShapeForSave.Invalid -> {
                _uiState.update { it.copy(boundaryError = shape.error, failureCount = it.failureCount + 1) }
                null
            }
        }
    }

    private suspend fun persist(
        zone: WatchZone,
        workFilter: WorkFilterUpdate,
    ) {
        if (editingZone != null) repository.update(zone, workFilter) else repository.create(zone)
    }

    /** Resets the one-shot dismiss-editor signal once the Route has acted on it. */
    public fun consumeSaveCompleted() {
        _uiState.update { it.copy(saveCompleted = false) }
    }
}

// Only a Pro user changes the filter. An edit that leaves it alone sends nothing, so a downgraded user can still
// save the zone and keys this app does not know survive.
private fun WatchZoneEditorUiState.workFilterUpdate(): WorkFilterUpdate {
    val filter = workFilter
    val isChange = if (isEditing) filter.selection != filter.stored else !filter.selection.isEmpty
    return if (filter.isPro && isChange) {
        WorkFilterUpdate.Set(filter.tagsToSend(), filter.groupsToSend())
    } else {
        WorkFilterUpdate.Unchanged
    }
}

private fun WatchZone.withWorkFilter(
    update: WorkFilterUpdate,
    stored: WatchZone?,
): WatchZone =
    when (update) {
        is WorkFilterUpdate.Set -> {
            copy(workTags = update.tags, workTagGroups = update.groups)
        }

        WorkFilterUpdate.Unchanged -> {
            copy(workTags = stored?.workTags.orEmpty(), workTagGroups = stored?.workTagGroups.orEmpty())
        }
    }

// A plain "personal" refusal is the zone quota. A refusal that needs Pro is about the trade filter.
private fun WatchZoneEditorUiState.withSaveFailure(error: DomainError): WatchZoneEditorUiState =
    when {
        error is DomainError.CustomShapeRequiresPaidPlan -> {
            copy(upsell = EditorUpsell.CUSTOM_SHAPE)
        }

        !isEditing && error is DomainError.InsufficientEntitlement && error.required != "pro" -> {
            copy(upsell = EditorUpsell.ZONE_QUOTA)
        }

        else -> {
            failed(error)
        }
    }

private fun WatchZoneEditorUiState.failed(error: DomainError): WatchZoneEditorUiState =
    copy(error = error, failureCount = failureCount + 1)

private fun WatchZoneEditorUiState.withSaveEnabled(): WatchZoneEditorUiState =
    copy(isSaveEnabled = geocodedCoordinate != null && name.isNotBlank() && isShapeReady())

private fun WatchZoneEditorUiState.isShapeReady(): Boolean =
    when (shapeMode) {
        WatchZoneShapeMode.CIRCLE -> true
        WatchZoneShapeMode.CUSTOM -> polygonVertices.size >= WatchZoneBoundary.MIN_VERTICES
    }

private fun WatchZoneEditorUiState.toPolygonDrawingState(): PolygonDrawingState =
    PolygonDrawingState(
        shapeMode = shapeMode,
        polygonVertices = polygonVertices,
        boundaryError = boundaryError,
    )

private fun WatchZoneEditorUiState.withPolygonDrawing(drawing: PolygonDrawingState): WatchZoneEditorUiState =
    copy(
        shapeMode = drawing.shapeMode,
        polygonVertices = drawing.polygonVertices,
        boundaryError = drawing.boundaryError,
    )

private fun WatchZoneEditorUiState.resolveShapeForSave(): ShapeForSave = toPolygonDrawingState().resolveShapeForSave()
