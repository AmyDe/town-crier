package uk.towncrierapp.presentation.features.watchzones

import uk.towncrierapp.domain.subscriptions.Entitlement
import uk.towncrierapp.domain.subscriptions.FeatureGate
import uk.towncrierapp.domain.subscriptions.SubscriptionTier
import uk.towncrierapp.domain.watchzones.WatchZone
import uk.towncrierapp.domain.watchzones.WatchZoneBoundary
import uk.towncrierapp.domain.watchzones.WatchZoneLimits

internal fun initialEditorState(
    tier: SubscriptionTier,
    limits: WatchZoneLimits,
    editingZone: WatchZone?,
): WatchZoneEditorUiState {
    val radius = (editingZone?.radiusMetres?.toFloat() ?: WatchZoneEditorUiState.DEFAULT_RADIUS_METRES)
    val boundary = editingZone?.boundary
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
            polygonVertices = boundary?.openRing().orEmpty(),
            storedBoundary = boundary,
            workFilter =
                WorkFilterState(
                    selection = WorkTagSelection.of(editingZone),
                    stored = WorkTagSelection.of(editingZone),
                    isPro = tier == SubscriptionTier.PRO,
                ),
        )
    return opened.copy(savedDraft = opened.draft())
}

// Leaves everything the user has entered alone, except a shape the tier can't send;
// save() clamps the radius to the tier in force then.
internal fun WatchZoneEditorUiState.withTier(tier: SubscriptionTier): WatchZoneEditorUiState {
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
    ).withShapeForTier()
}

private fun WatchZoneEditorUiState.withShapeForTier(): WatchZoneEditorUiState {
    if (allowsCustomBoundary) return this
    val stored = storedBoundary ?: return copy(shapeMode = WatchZoneShapeMode.CIRCLE, boundaryError = null)
    return copy(
        shapeMode = WatchZoneShapeMode.CUSTOM,
        polygonVertices = stored.openRing(),
        boundaryError = null,
    )
}

// The editor holds the ring as drawn, without the closing repeat.
private fun WatchZoneBoundary.openRing() = vertices.dropLast(1)
