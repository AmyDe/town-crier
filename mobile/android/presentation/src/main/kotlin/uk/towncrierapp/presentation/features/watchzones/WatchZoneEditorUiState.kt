package uk.towncrierapp.presentation.features.watchzones

import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.subscriptions.Entitlement
import uk.towncrierapp.domain.subscriptions.FeatureGate
import uk.towncrierapp.domain.subscriptions.SubscriptionTier
import uk.towncrierapp.domain.watchzones.Coordinate
import uk.towncrierapp.domain.watchzones.WatchZoneBoundary

/**
 * `WatchZoneEditorScreen` state. [saveCompleted] is a one-shot signal: the Route dismisses the editor and calls
 * [WatchZoneEditorViewModel.consumeSaveCompleted]. [upsell] is the sheet shown over the editor, which stays open.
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
    val upsell: EditorUpsell? = null,
    // [polygonVertices] is the open ring as drawn so far (no closing repeat).
    val allowsCustomBoundary: Boolean = false,
    val shapeMode: WatchZoneShapeMode = WatchZoneShapeMode.CIRCLE,
    val polygonVertices: List<Coordinate> = emptyList(),
    val boundaryError: DomainError? = null,
    // Differs for each failure, so that a repeat of the same error is still announced.
    val failureCount: Int = 0,
    val isSaving: Boolean = false,
    // The shape of the zone being edited, as the server holds it.
    val storedBoundary: WatchZoneBoundary? = null,
    val workFilter: WorkFilterState = WorkFilterState(),
    // What the editor opened with.
    val savedDraft: EditorDraft = EditorDraft(),
) {
    /** True when leaving now would throw away something the user entered or changed. */
    val hasUnsavedChanges: Boolean
        get() = draft() != savedDraft

    /** The zone has a custom shape that the user's tier can no longer change. */
    val isShapeLocked: Boolean
        get() = storedBoundary != null && !allowsCustomBoundary

    val bannerError: DomainError?
        get() = error ?: boundaryError

    val showsLargeZoneWarning: Boolean
        get() = isLargeZone(shapeMode, radiusMetres, polygonVertices)

    public companion object {
        public const val MIN_RADIUS_METRES: Float = 100f
        public const val DEFAULT_RADIUS_METRES: Float = 1_000f
    }
}

/** The upgrade prompts that the editor shows over itself. */
public enum class EditorUpsell {
    CUSTOM_SHAPE,
    INSTANT_ALERTS,
    ZONE_QUOTA,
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
