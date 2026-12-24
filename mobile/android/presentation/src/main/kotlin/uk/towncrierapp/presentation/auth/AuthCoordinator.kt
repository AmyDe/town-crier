package uk.towncrierapp.presentation.auth

import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import uk.towncrierapp.domain.auth.AuthSession
import uk.towncrierapp.domain.auth.AuthenticationService
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.onboarding.OnboardingRepository
import uk.towncrierapp.domain.profile.UserProfileRepository
import uk.towncrierapp.domain.subscriptions.SubscriptionTier
import uk.towncrierapp.domain.subscriptions.SubscriptionTierCache
import uk.towncrierapp.domain.subscriptions.resolveTier
import uk.towncrierapp.domain.watchzones.WatchZoneRepository

/** One account's tier and onboarding state. The tier merge is [resolveTier]; there is no store tier. */
public class AuthCoordinator(
    private val authService: AuthenticationService,
    private val userProfileRepository: UserProfileRepository,
    private val tierCache: SubscriptionTierCache,
    private val watchZoneRepository: WatchZoneRepository,
    private val onboardingRepository: OnboardingRepository,
    private val onOnboardingRequired: () -> Unit = {},
) {
    private val _subscriptionTier = MutableStateFlow(SubscriptionTier.FREE)
    public val subscriptionTier: StateFlow<SubscriptionTier> = _subscriptionTier.asStateFlow()

    private val _onboardingPresentation = MutableStateFlow(OnboardingPresentation.Undetermined)

    /** Whether the onboarding wizard should be shown - `Undetermined` (render a loading screen) until [onSignedIn] knows. */
    public val onboardingPresentation: StateFlow<OnboardingPresentation> = _onboardingPresentation.asStateFlow()

    /**
     * Run once per signed-in account. Publishes the cached tier and the device's onboarding latch first, then the
     * server's answers. Writes nothing after its coroutine is cancelled. The watch-zone check must stay last:
     * moving it earlier reproduces a production bug.
     */
    public suspend fun onSignedIn() {
        val cachedTier = tierCache.read() ?: SubscriptionTier.FREE
        _subscriptionTier.value = cachedTier
        // The latch only spares a returning user the loading screen; the zone count below still decides.
        if (onboardingRepository.isOnboardingComplete()) {
            _onboardingPresentation.value = OnboardingPresentation.NotRequired
        }
        val jwtTier = tierOrNull { authService.currentSession() } ?: SubscriptionTier.FREE

        var resolved = resolveTier(ensureProfileTier(), cachedTier, jwtTier)

        if (resolved == SubscriptionTier.FREE) {
            // Winner is Free — the JWT tier claim may be stale (e.g. right after
            // an upgrade). Refresh once and re-resolve; never loop beyond this.
            val refreshedJwtTier = tierOrNull { authService.refreshSession() } ?: jwtTier
            resolved = resolveTier(ensureProfileTier(), cachedTier, refreshedJwtTier)
        }

        currentCoroutineContext().ensureActive()
        _subscriptionTier.value = resolved
        tierCache.write(resolved)

        val presentation = resolveOnboardingPresentation()
        currentCoroutineContext().ensureActive()
        _onboardingPresentation.value = presentation
        if (presentation == OnboardingPresentation.Required) onOnboardingRequired()
    }

    /** Forces the gate to `NotRequired` once the wizard itself has finished - completion is best-effort, so this doesn't re-check the server. */
    public fun onOnboardingCompleted() {
        _onboardingPresentation.value = OnboardingPresentation.NotRequired
    }

    @Suppress("SwallowedException", "TooGenericExceptionCaught")
    // The credentials SDK and transport can fail in ways that are not DomainError; none may crash the app.
    private suspend fun tierOrNull(session: suspend () -> AuthSession?): SubscriptionTier? =
        try {
            session()?.subscriptionTier
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            null
        }

    /** `null` on failure — [resolveTier] treats that as "server tier unknown", falling back to `max(cachedTier, jwtTier)` rather than Free. */
    @Suppress("SwallowedException")
    private suspend fun ensureProfileTier(): SubscriptionTier? =
        try {
            userProfileRepository.ensureProfile().tier
        } catch (e: CancellationException) {
            throw e
        } catch (e: DomainError) {
            null
        }

    /**
     * Fails open to [OnboardingPresentation.NotRequired] on a transport
     * error - a transient failure checking zone count must never strand a
     * returning user on an indefinite loading screen, and must never trap
     * them in the wizard either.
     */
    @Suppress("SwallowedException")
    private suspend fun resolveOnboardingPresentation(): OnboardingPresentation =
        try {
            if (watchZoneRepository.zones().isEmpty()) {
                OnboardingPresentation.Required
            } else {
                OnboardingPresentation.NotRequired
            }
        } catch (e: CancellationException) {
            throw e
        } catch (e: DomainError) {
            OnboardingPresentation.NotRequired
        }
}
