package uk.towncrierapp.presentation.features.onboarding

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import uk.towncrierapp.domain.anonymous.AnonymousArea
import uk.towncrierapp.domain.anonymous.AnonymousAreaRepository
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.onboarding.OnboardingRepository
import uk.towncrierapp.domain.subscriptions.Entitlement
import uk.towncrierapp.domain.subscriptions.FeatureGate
import uk.towncrierapp.domain.subscriptions.SubscriptionTier
import uk.towncrierapp.domain.watchzones.Coordinate
import uk.towncrierapp.domain.watchzones.Postcode
import uk.towncrierapp.domain.watchzones.PostcodeGeocoder
import uk.towncrierapp.domain.watchzones.WatchZone
import uk.towncrierapp.domain.watchzones.WatchZoneId
import uk.towncrierapp.domain.watchzones.WatchZoneLimits
import uk.towncrierapp.domain.watchzones.WatchZoneRepository
import uk.towncrierapp.presentation.features.watchzones.PolygonDrawingState
import uk.towncrierapp.presentation.features.watchzones.ShapeForSave
import uk.towncrierapp.presentation.features.watchzones.WatchZoneShapeEvent
import uk.towncrierapp.presentation.features.watchzones.WatchZoneShapeMode
import uk.towncrierapp.presentation.features.watchzones.applyShapeEvent
import uk.towncrierapp.presentation.features.watchzones.resolveShapeForSave
import java.util.UUID

private val INSTANT_ALERT_ENTITLEMENT = Entitlement.STATUS_CHANGE_ALERTS

/**
 * Drives the onboarding wizard: postcode, watch zone size or shape, then notifications. One instance serves the
 * whole wizard, so that a tier that loads or changes mid-flow keeps what the user already entered.
 */
@Suppress("TooManyFunctions")
// Each wizard interaction is single-purpose; splitting the class would only dodge the function count.
public class OnboardingViewModel(
    private val postcodeGeocoder: PostcodeGeocoder,
    private val watchZoneRepository: WatchZoneRepository,
    private val onboardingRepository: OnboardingRepository,
    tier: SubscriptionTier,
    prefill: AnonymousArea? = null,
    private val areas: AnonymousAreaRepository? = null,
) : ViewModel() {
    private val _uiState = MutableStateFlow(initialState(tier).prefilled(prefill))
    public val uiState: StateFlow<OnboardingUiState> = _uiState.asStateFlow()

    /** Leaves the welcome step. Every later step has its own action. */
    public fun advance() {
        _uiState.update {
            if (it.step == OnboardingStep.Welcome) it.copy(step = OnboardingStep.Postcode) else it
        }
    }

    /** Goes one step back, discarding a drawn shape when it leaves the drawing step. */
    public fun back() {
        val state = _uiState.value
        if (state.isBusy) return
        val previous = previousStep(state) ?: return
        _uiState.update {
            val withNewStep = it.copy(step = previous)
            if (state.step == OnboardingStep.BoundaryDrawing) withNewStep.discardCustomShapeDrawing() else withNewStep
        }
    }

    public fun updatePostcode(value: String) {
        _uiState.update { if (it.isLookingUpPostcode) it else it.copy(postcodeInput = value) }
    }

    /** Checks the format on the device, then finds the postcode and moves to the radius step. */
    public fun submitPostcode() {
        val state = _uiState.value
        if (state.step != OnboardingStep.Postcode || state.isLookingUpPostcode) return
        val postcode = Postcode.parse(state.postcodeInput)
        if (postcode == null) {
            _uiState.update { it.copy(postcodeError = DomainError.InvalidPostcode(state.postcodeInput)) }
            return
        }
        _uiState.update { it.copy(isLookingUpPostcode = true, postcodeError = null) }
        viewModelScope.launch {
            try {
                val coordinate = postcodeGeocoder.geocode(postcode.value)
                _uiState.update { it.withLocation(postcode, coordinate) }
            } catch (e: CancellationException) {
                throw e
            } catch (e: DomainError) {
                _uiState.update { it.copy(isLookingUpPostcode = false, postcodeError = e) }
            }
        }
    }

    public fun updateRadius(value: Float) {
        _uiState.update { it.copy(radiusMetres = value) }
    }

    /** Builds the [WatchZone] in memory only - nothing is saved until [completeOnboarding] - and advances to the notification-permission step. */
    public fun confirmRadius() {
        val state = _uiState.value
        val coordinate = state.geocodedCoordinate ?: return
        val limits = WatchZoneLimits(state.tier)
        val zone =
            WatchZone(
                id = WatchZoneId(UUID.randomUUID().toString()),
                name = state.zoneName(),
                centre = coordinate,
                radiusMetres = limits.clampRadius(state.radiusMetres.toDouble()),
            )
        _uiState.update { it.copy(pendingZone = zone, step = OnboardingStep.NotificationPermission) }
    }

    /**
     * Routes every shape-mode/polygon-drawing interaction on
     * [OnboardingStep.BoundaryDrawing] through
     * [PolygonDrawingState.applyShapeEvent], shared with the editor.
     */
    public fun onShapeEvent(event: WatchZoneShapeEvent) {
        _uiState.update { state ->
            state.withPolygonDrawing(state.toPolygonDrawingState().applyShapeEvent(event, state.allowsCustomBoundary))
        }
    }

    /**
     * Re-entry point for a user whose tier already allows a custom shape (an
     * already-Personal/Pro user, or one who backed out of drawing and wants
     * back in). Only takes effect while sitting on [OnboardingStep.Radius]
     * and entitled; a no-op from any other step or tier.
     */
    public fun selectCustomShape() {
        _uiState.update { it.enterBoundaryDrawingIfEligible() }
    }

    /**
     * For a purchase made from the radius step: applies [newTier], then opens the drawing step if the user is still
     * on the radius step and the tier now allows a custom shape.
     */
    public fun reconcileTierAfterCustomShapeUpgrade(newTier: SubscriptionTier) {
        reconcileTierAfterUpgrade(newTier)
        _uiState.update { it.enterBoundaryDrawingIfEligible() }
    }

    /**
     * Builds the [WatchZone] from the drawn boundary and advances to the
     * notification-permission step - the [OnboardingStep.BoundaryDrawing]
     * counterpart to [confirmRadius]. Centre/radius are derived from the
     * boundary (centroid + enclosing radius) so circle-shaped read paths
     * keep working. A no-op below three points
     * (matches the disabled confirm button); surfaces
     * [OnboardingUiState.boundaryError] instead of advancing if the vertices
     * somehow fail [uk.towncrierapp.domain.watchzones.WatchZoneBoundary.of]
     * validation at this point.
     */
    public fun confirmBoundary() {
        val state = _uiState.value
        if (state.geocodedCoordinate == null) return
        when (val shape = state.toPolygonDrawingState().resolveShapeForSave()) {
            ShapeForSave.Circle, ShapeForSave.NotReady -> {
                Unit
            }

            is ShapeForSave.Invalid -> {
                _uiState.update { it.copy(boundaryError = shape.error) }
            }

            is ShapeForSave.Custom -> {
                val boundary = shape.boundary
                val zone =
                    WatchZone(
                        id = WatchZoneId(UUID.randomUUID().toString()),
                        name = state.zoneName(),
                        centre = boundary.centroid,
                        radiusMetres = boundary.enclosingRadiusMetres,
                        boundary = boundary,
                    )
                _uiState.update { it.copy(pendingZone = zone, step = OnboardingStep.NotificationPermission) }
            }
        }
    }

    /** The user asked for notifications. The wizard waits for [onNotificationPermissionAnswered]. */
    public fun requestNotificationPermission() {
        _uiState.update {
            if (it.pendingZone == null || it.isBusy) it else it.copy(isRequestingPermission = true)
        }
    }

    /** Completes the wizard whatever the answer was, and also when the system has nothing to ask. */
    public fun onNotificationPermissionAnswered() {
        completeOnboarding()
    }

    /**
     * Saves the zone, sets the device latch and signals completion, once. A failed save does not hold the user in
     * the wizard: the Zones tab shows no zone and offers to add one. The stored area the wizard started from is
     * removed only once a zone at its location exists.
     */
    @Suppress("SwallowedException")
    public fun completeOnboarding() {
        val state = _uiState.value
        val zone = state.pendingZone ?: return
        if (state.isCompleting || state.isComplete) return
        _uiState.update { it.copy(isCompleting = true, isRequestingPermission = false) }
        viewModelScope.launch {
            try {
                watchZoneRepository.create(zone)
                if (state.keptArea != null) areas?.clear()
            } catch (e: CancellationException) {
                throw e
            } catch (e: DomainError) {
                // Deliberately ignored, as above.
            }
            onboardingRepository.setOnboardingComplete(true)
            _uiState.update { it.copy(isCompleting = false, isComplete = true) }
        }
    }

    /** Applies a tier that loaded or changed while the wizard is on screen. */
    public fun reconcileTierAfterUpgrade(newTier: SubscriptionTier) {
        _uiState.update { it.withTier(newTier) }
    }
}

private fun previousStep(state: OnboardingUiState): OnboardingStep? =
    when (state.step) {
        OnboardingStep.Welcome -> {
            null
        }

        OnboardingStep.Postcode -> {
            OnboardingStep.Welcome
        }

        OnboardingStep.Radius -> {
            OnboardingStep.Postcode
        }

        OnboardingStep.BoundaryDrawing -> {
            OnboardingStep.Radius
        }

        OnboardingStep.NotificationPermission -> {
            if (state.shapeMode == WatchZoneShapeMode.CUSTOM) OnboardingStep.BoundaryDrawing else OnboardingStep.Radius
        }
    }

private fun initialState(tier: SubscriptionTier): OnboardingUiState {
    val limits = WatchZoneLimits(tier)
    return OnboardingUiState(
        tier = tier,
        maxRadiusMetres = limits.maxRadiusMetres.toFloat(),
        hasInstantAlertEntitlement = FeatureGate(tier).hasEntitlement(INSTANT_ALERT_ENTITLEMENT),
        allowsCustomBoundary = limits.allowsCustomBoundary,
    )
}

private fun OnboardingUiState.toPolygonDrawingState(): PolygonDrawingState =
    PolygonDrawingState(
        shapeMode = shapeMode,
        polygonVertices = polygonVertices,
        boundaryError = boundaryError,
    )

private fun OnboardingUiState.withPolygonDrawing(drawing: PolygonDrawingState): OnboardingUiState =
    copy(
        shapeMode = drawing.shapeMode,
        polygonVertices = drawing.polygonVertices,
        boundaryError = drawing.boundaryError,
    )

private fun OnboardingUiState.discardCustomShapeDrawing(): OnboardingUiState = withPolygonDrawing(PolygonDrawingState())

private fun OnboardingUiState.enterBoundaryDrawingIfEligible(): OnboardingUiState =
    if (step == OnboardingStep.Radius && allowsCustomBoundary) {
        copy(shapeMode = WatchZoneShapeMode.CUSTOM, step = OnboardingStep.BoundaryDrawing)
    } else {
        this
    }

private fun OnboardingUiState.withLocation(
    postcode: Postcode,
    coordinate: Coordinate,
): OnboardingUiState {
    val done = copy(isLookingUpPostcode = false)
    // The user can go back while the lookup runs.
    if (step != OnboardingStep.Postcode) return done
    return done.copy(resolvedPostcode = postcode, geocodedCoordinate = coordinate, step = OnboardingStep.Radius)
}

private fun OnboardingUiState.withTier(newTier: SubscriptionTier): OnboardingUiState {
    val limits = WatchZoneLimits(newTier)
    val newMax = limits.maxRadiusMetres.toFloat()
    val updated =
        copy(
            tier = newTier,
            maxRadiusMetres = newMax,
            radiusMetres = minOf(radiusMetres, newMax),
            hasInstantAlertEntitlement = FeatureGate(newTier).hasEntitlement(INSTANT_ALERT_ENTITLEMENT),
            allowsCustomBoundary = limits.allowsCustomBoundary,
        )
    if (!limits.allowsCustomBoundary && shapeMode == WatchZoneShapeMode.CUSTOM) return updated.withoutCustomShape()
    val zone = pendingZone ?: return updated
    if (zone.boundary != null) return updated
    return updated.copy(pendingZone = zone.copy(radiusMetres = limits.clampRadius(zone.radiusMetres)))
}

private fun OnboardingUiState.withoutCustomShape(): OnboardingUiState {
    val isPastRadius = step == OnboardingStep.BoundaryDrawing || step == OnboardingStep.NotificationPermission
    return discardCustomShapeDrawing().copy(
        pendingZone = null,
        step = if (isPastRadius) OnboardingStep.Radius else step,
    )
}
