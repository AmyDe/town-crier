package uk.towncrierapp.presentation.features.watchzones

import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.subscriptions.Entitlement
import uk.towncrierapp.domain.subscriptions.FeatureGate
import uk.towncrierapp.domain.subscriptions.SubscriptionTier
import uk.towncrierapp.domain.watchzones.Coordinate

/**
 * `WatchZoneEditorScreen` state. [saveCompleted]/[navigateToPaywall] are
 * one-shot signals the Route reconciles (coroutines-and-flow.md "One-shot
 * effects") rather than navigating from the ViewModel: the Route observes
 * them, performs the dismiss/paywall-route side effect, then calls
 * [WatchZoneEditorViewModel.consumeSaveCompleted]/[WatchZoneEditorViewModel.consumeNavigateToPaywall]
 * to reset the flag.
 */
public data class WatchZoneEditorUiState(
    val isEditing: Boolean = false,
    val name: String = "",
    val postcode: String = "",
    val radiusMetres: Float = DEFAULT_RADIUS_METRES,
    val minRadiusMetres: Float = MIN_RADIUS_METRES,
    val maxRadiusMetres: Float = DEFAULT_RADIUS_METRES,
    val geocodedCoordinate: Coordinate? = null,
    val pushEnabled: Boolean = true,
    val emailInstantEnabled: Boolean = true,
    val isLoading: Boolean = false,
    val error: DomainError? = null,
    val featureGate: FeatureGate = FeatureGate(SubscriptionTier.FREE),
    val instantAlertEntitlement: Entitlement = Entitlement.STATUS_CHANGE_ALERTS,
    val canUnlockLargerRadius: Boolean = false,
    val isSaveEnabled: Boolean = false,
    val saveCompleted: Boolean = false,
    val navigateToPaywall: Boolean = false,
    // [polygonVertices] is the open ring as drawn so far (no closing repeat).
    val allowsCustomBoundary: Boolean = false,
    val shapeMode: WatchZoneShapeMode = WatchZoneShapeMode.CIRCLE,
    val polygonVertices: List<Coordinate> = emptyList(),
    val isPolygonClosed: Boolean = false,
    val canClosePolygon: Boolean = false,
    val boundaryError: Boolean = false,
    val workFilter: WorkFilterState = WorkFilterState(),
    // What the editor opened with.
    val savedDraft: EditorDraft = EditorDraft(),
) {
    /** True when leaving now would throw away something the user entered or changed. */
    val hasUnsavedChanges: Boolean
        get() = draft() != savedDraft

    val showsLargeZoneWarning: Boolean
        get() = isLargeZone(shapeMode, radiusMetres, polygonVertices)

    public companion object {
        public const val MIN_RADIUS_METRES: Float = 100f
        public const val DEFAULT_RADIUS_METRES: Float = 1_000f
    }
}

/** The part of the editor that the user fills in. */
public data class EditorDraft(
    val name: String = "",
    val postcode: String = "",
    val coordinate: Coordinate? = null,
    val radiusMetres: Float = WatchZoneEditorUiState.DEFAULT_RADIUS_METRES,
    val pushEnabled: Boolean = true,
    val emailInstantEnabled: Boolean = true,
    val shapeMode: WatchZoneShapeMode = WatchZoneShapeMode.CIRCLE,
    val polygonVertices: List<Coordinate> = emptyList(),
    val workSelection: WorkTagSelection = WorkTagSelection(),
)

internal fun WatchZoneEditorUiState.draft(): EditorDraft =
    EditorDraft(
        name = name,
        postcode = postcode,
        coordinate = geocodedCoordinate,
        radiusMetres = radiusMetres,
        pushEnabled = pushEnabled,
        emailInstantEnabled = emailInstantEnabled,
        shapeMode = shapeMode,
        polygonVertices = polygonVertices,
        workSelection = workFilter.selection,
    )
