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
import uk.towncrierapp.domain.subscriptions.FeatureGate
import uk.towncrierapp.domain.subscriptions.SubscriptionTier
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
 * radius limits, the Pro trade filter, and the two instant-alert toggles. Navigation
 * (dismiss-on-save, route-to-paywall) is modelled as state the Route reconciles — see [WatchZoneEditorUiState].
 */
@Suppress("TooManyFunctions")
// One function per independent editor interaction.
public class WatchZoneEditorViewModel(
    private val geocoder: PostcodeGeocoder,
    private val repository: WatchZoneRepository,
    private val tier: StateFlow<SubscriptionTier>,
    private val editingZone: WatchZone? = null,
    private val catalogRepository: WorkTagCatalogRepository,
) : ViewModel() {
    private val limits: WatchZoneLimits
        get() = WatchZoneLimits(tier.value)

    private val _uiState = MutableStateFlow(initialState(tier.value, limits, editingZone))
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

    /** Surfaces the in-editor subscription upsell when a free-tier user taps a locked instant-alert toggle. */
    public fun requestInstantAlertUpgrade() {
        _uiState.update { it.copy(navigateToPaywall = true) }
    }

    /**
     * Single entry point for shape-mode and polygon-drawing interactions; the
     * rules live in [PolygonDrawingState.applyShapeEvent], shared with
     * onboarding's custom-shape step.
     */
    public fun onShapeEvent(event: WatchZoneShapeEvent) {
        _uiState.update { state ->
            state
                .withPolygonDrawing(state.toPolygonDrawingState().applyShapeEvent(event, limits.allowsCustomBoundary))
                .withSaveEnabled()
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
        viewModelScope.launch {
            _uiState.update { it.copy(isLoading = true, error = null) }
            try {
                val coordinate = geocoder.geocode(_uiState.value.postcode)
                _uiState.update {
                    it
                        .copy(
                            geocodedCoordinate = coordinate,
                            isLoading = false,
                            name = it.name.ifBlank { it.postcode.trim() },
                        ).withSaveEnabled()
                }
            } catch (e: CancellationException) {
                throw e
            } catch (e: DomainError) {
                _uiState.update { it.copy(isLoading = false, error = e) }
            }
        }
    }

    /**
     * Persists the zone. On a quota breach
     * ([DomainError.InsufficientEntitlement]) routes to the paywall
     * placeholder and leaves `error` unset — the Route dismisses the editor.
     * Any other failure sets the inline error and leaves the editor open.
     */
    @Suppress("SwallowedException")
    // Deliberate degrade path: a quota breach routes to the paywall
    // placeholder — the UI only needs THAT it happened, not the exception itself.
    public fun save() {
        val state = _uiState.value
        val coordinate = state.geocodedCoordinate ?: return
        val boundary =
            when (val shape = state.resolveShapeForSave()) {
                ShapeForSave.Circle -> {
                    null
                }

                is ShapeForSave.Custom -> {
                    shape.boundary
                }

                ShapeForSave.NotReady -> {
                    return
                }

                ShapeForSave.Invalid -> {
                    _uiState.update { it.copy(boundaryError = true) }
                    return
                }
            }
        val workFilter = state.workFilterUpdate()
        viewModelScope.launch {
            _uiState.update { it.copy(error = null) }
            val zone =
                WatchZone(
                    id = editingZone?.id ?: WatchZoneId(UUID.randomUUID().toString()),
                    name = state.name.trim(),
                    // A drawn shape isn't clamped to the tier's radius cap; the
                    // server is the source of truth on `boundary_too_large`.
                    centre = boundary?.centroid ?: coordinate,
                    radiusMetres = boundary?.enclosingRadiusMetres ?: limits.clampRadius(state.radiusMetres.toDouble()),
                    authorityId = editingZone?.authorityId ?: 0,
                    pushEnabled = state.pushEnabled,
                    emailInstantEnabled = state.emailInstantEnabled,
                    boundary = boundary,
                ).withWorkFilter(workFilter, stored = editingZone)
            try {
                persist(zone, workFilter)
                _uiState.update { it.copy(saveCompleted = true) }
            } catch (e: CancellationException) {
                throw e
            } catch (e: DomainError.InsufficientEntitlement) {
                _uiState.update { it.copy(navigateToPaywall = true) }
            } catch (e: DomainError.WorkTagsOutOfDate) {
                _uiState.update { it.copy(error = e) }
                loadCatalog(bypassCache = true)
            } catch (e: DomainError) {
                _uiState.update { it.copy(error = e) }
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

    /** Resets the one-shot route-to-paywall signal once the Route has acted on it. */
    public fun consumeNavigateToPaywall() {
        _uiState.update { it.copy(navigateToPaywall = false) }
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

// Leaves everything the user has entered alone; save() clamps the radius to the tier in force then.
private fun WatchZoneEditorUiState.withTier(tier: SubscriptionTier): WatchZoneEditorUiState {
    val limits = WatchZoneLimits(tier)
    return copy(
        maxRadiusMetres = limits.maxRadiusMetres.toFloat(),
        featureGate = FeatureGate(tier),
        canUnlockLargerRadius = tier < SubscriptionTier.PRO,
        allowsCustomBoundary = limits.allowsCustomBoundary,
        workFilter =
            workFilter.copy(
                isPro = tier == SubscriptionTier.PRO,
                isPickerShown = workFilter.isPickerShown && tier == SubscriptionTier.PRO,
            ),
    )
}

private fun WatchZoneEditorUiState.withSaveEnabled(): WatchZoneEditorUiState =
    copy(isSaveEnabled = geocodedCoordinate != null && name.isNotBlank() && isShapeReady())

/** A circle is always ready to save; a custom shape needs its polygon closed first. */
private fun WatchZoneEditorUiState.isShapeReady(): Boolean =
    when (shapeMode) {
        WatchZoneShapeMode.CIRCLE -> true
        WatchZoneShapeMode.CUSTOM -> isPolygonClosed
    }

private fun WatchZoneEditorUiState.toPolygonDrawingState(): PolygonDrawingState =
    PolygonDrawingState(
        shapeMode = shapeMode,
        polygonVertices = polygonVertices,
        isPolygonClosed = isPolygonClosed,
        canClosePolygon = canClosePolygon,
        boundaryError = boundaryError,
    )

private fun WatchZoneEditorUiState.withPolygonDrawing(drawing: PolygonDrawingState): WatchZoneEditorUiState =
    copy(
        shapeMode = drawing.shapeMode,
        polygonVertices = drawing.polygonVertices,
        isPolygonClosed = drawing.isPolygonClosed,
        canClosePolygon = drawing.canClosePolygon,
        boundaryError = drawing.boundaryError,
    )

private fun WatchZoneEditorUiState.resolveShapeForSave(): ShapeForSave = toPolygonDrawingState().resolveShapeForSave()

private fun initialState(
    tier: SubscriptionTier,
    limits: WatchZoneLimits,
    editingZone: WatchZone?,
): WatchZoneEditorUiState {
    val radius = (editingZone?.radiusMetres?.toFloat() ?: WatchZoneEditorUiState.DEFAULT_RADIUS_METRES)
    // WatchZoneBoundary.vertices is the closed ring (first vertex repeated
    // last); the editor's own [WatchZoneEditorUiState.polygonVertices]
    // mirrors the open, as-tapped ring instead, so the closing repeat is
    // dropped here and re-added by WatchZoneBoundary.of on save/close.
    val boundary = editingZone?.boundary
    val polygonVertices = boundary?.vertices?.dropLast(1).orEmpty()
    val opened =
        WatchZoneEditorUiState(
            isEditing = editingZone != null,
            name = editingZone?.name.orEmpty(),
            radiusMetres = radius,
            maxRadiusMetres = limits.maxRadiusMetres.toFloat(),
            geocodedCoordinate = editingZone?.centre,
            pushEnabled = editingZone?.pushEnabled ?: true,
            emailInstantEnabled = editingZone?.emailInstantEnabled ?: true,
            featureGate = FeatureGate(tier),
            instantAlertEntitlement = Entitlement.STATUS_CHANGE_ALERTS,
            canUnlockLargerRadius = tier < SubscriptionTier.PRO,
            isSaveEnabled = editingZone != null,
            allowsCustomBoundary = limits.allowsCustomBoundary,
            shapeMode = if (boundary != null) WatchZoneShapeMode.CUSTOM else WatchZoneShapeMode.CIRCLE,
            polygonVertices = polygonVertices,
            isPolygonClosed = boundary != null,
            canClosePolygon = polygonVertices.size >= WatchZoneBoundary.MIN_VERTICES,
            workFilter =
                WorkFilterState(
                    selection = WorkTagSelection.of(editingZone),
                    stored = WorkTagSelection.of(editingZone),
                    isPro = tier == SubscriptionTier.PRO,
                ),
        )
    return opened.copy(savedDraft = opened.draft())
}
