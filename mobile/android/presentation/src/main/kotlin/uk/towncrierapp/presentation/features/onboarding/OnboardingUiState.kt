package uk.towncrierapp.presentation.features.onboarding

import uk.towncrierapp.domain.anonymous.AnonymousArea
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.subscriptions.SubscriptionTier
import uk.towncrierapp.domain.watchzones.Coordinate
import uk.towncrierapp.domain.watchzones.Postcode
import uk.towncrierapp.domain.watchzones.WatchZone
import uk.towncrierapp.presentation.features.watchzones.WatchZoneShapeMode
import uk.towncrierapp.presentation.features.watchzones.isLargeZone

/**
 * `OnboardingScreen` state. [isComplete] is a one-shot signal the Route
 * reconciles by leaving the wizard for the main app - the ViewModel itself
 * never navigates.
 */
public data class OnboardingUiState(
    val step: OnboardingStep = OnboardingStep.Welcome,
    val tier: SubscriptionTier = SubscriptionTier.FREE,
    val postcodeInput: String = "",
    val isLookingUpPostcode: Boolean = false,
    val resolvedPostcode: Postcode? = null,
    val prefillArea: AnonymousArea? = null,
    val geocodedCoordinate: Coordinate? = null,
    val postcodeError: DomainError? = null,
    val radiusMetres: Float = DEFAULT_RADIUS_METRES,
    val minRadiusMetres: Float = MIN_RADIUS_METRES,
    val maxRadiusMetres: Float = DEFAULT_RADIUS_METRES,
    val pendingZone: WatchZone? = null,
    val hasInstantAlertEntitlement: Boolean = false,
    val isCompleting: Boolean = false,
    val isRequestingPermission: Boolean = false,
    val isComplete: Boolean = false,
    // Must be kept in step with [tier] wherever that field changes.
    val allowsCustomBoundary: Boolean = false,
    val shapeMode: WatchZoneShapeMode = WatchZoneShapeMode.CIRCLE,
    val polygonVertices: List<Coordinate> = emptyList(),
    val boundaryError: DomainError? = null,
) {
    val canUnlockLargerRadius: Boolean
        get() = tier < SubscriptionTier.PRO

    /** False on the first step, where Back leaves the app. */
    val canGoBack: Boolean
        get() = step != OnboardingStep.Welcome

    /** True while the last step waits for the permission answer or saves. */
    val isBusy: Boolean
        get() = isRequestingPermission || isCompleting

    val showsLargeZoneWarning: Boolean
        get() = isLargeZone(shapeMode, radiusMetres, polygonVertices)

    public companion object {
        public const val MIN_RADIUS_METRES: Float = 100f
        public const val DEFAULT_RADIUS_METRES: Float = 1_000f
    }
}

internal fun OnboardingUiState.prefilled(area: AnonymousArea?): OnboardingUiState {
    if (area == null) return this
    return copy(
        step = OnboardingStep.Radius,
        postcodeInput = area.postcode.value,
        resolvedPostcode = area.postcode,
        geocodedCoordinate = area.centre,
        radiusMetres = area.radiusMetres.toFloat().coerceAtMost(maxRadiusMetres),
        prefillArea = area,
    )
}

/** The stored area the wizard started from, while the wizard is still at its location. */
internal val OnboardingUiState.keptArea: AnonymousArea?
    get() = prefillArea?.takeIf { area -> geocodedCoordinate?.let(area::isCentredAt) == true }

internal fun OnboardingUiState.zoneName(): String = keptArea?.name ?: resolvedPostcode?.value ?: postcodeInput.trim()
