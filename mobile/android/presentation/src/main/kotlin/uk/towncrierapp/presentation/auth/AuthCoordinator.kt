package uk.towncrierapp.presentation.auth

import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.onboarding.OnboardingRepository
import uk.towncrierapp.domain.subscriptions.PurchaseSync
import uk.towncrierapp.domain.subscriptions.SubscriptionTier
import uk.towncrierapp.domain.watchzones.WatchZoneRepository

/** One account's tier and onboarding state. */
public class AuthCoordinator(
    private val tiers: SubscriptionTierResolver,
    private val watchZoneRepository: WatchZoneRepository,
    private val onboardingRepository: OnboardingRepository,
    private val onOnboardingRequired: () -> Unit = {},
) {
    private val _subscriptionTier = MutableStateFlow(SubscriptionTier.FREE)
    public val subscriptionTier: StateFlow<SubscriptionTier> = _subscriptionTier.asStateFlow()

    private val _isPurchaseClaimedElsewhere = MutableStateFlow(false)

    /** A store purchase belongs to a different account, and the user has not yet dismissed the alert. */
    public val isPurchaseClaimedElsewhere: StateFlow<Boolean> = _isPurchaseClaimedElsewhere.asStateFlow()

    private val resolving = Mutex()

    private val _onboardingPresentation = MutableStateFlow(OnboardingPresentation.Undetermined)

    /** Whether the onboarding wizard should be shown - `Undetermined` (render a loading screen) until [onSignedIn] knows. */
    public val onboardingPresentation: StateFlow<OnboardingPresentation> = _onboardingPresentation.asStateFlow()

    /**
     * Run once per signed-in account. Publishes the cached tier and the device's onboarding latch first, then the
     * server's answers. Writes nothing after its coroutine is cancelled. The watch-zone check must stay last:
     * moving it earlier reproduces a production bug.
     */
    public suspend fun onSignedIn() {
        val cachedTier = tiers.tierCache.read() ?: SubscriptionTier.FREE
        _subscriptionTier.value = cachedTier
        // The latch only spares a returning user the loading screen; the zone count below still decides.
        if (onboardingRepository.isOnboardingComplete()) {
            _onboardingPresentation.value = OnboardingPresentation.NotRequired
        }
        resolve(cachedTier, refreshWhenFree = true)

        val presentation = resolveOnboardingPresentation()
        currentCoroutineContext().ensureActive()
        _onboardingPresentation.value = presentation
        if (presentation == OnboardingPresentation.Required) onOnboardingRequired()
    }

    /** Run on resume, when the paywall closes and when the store reports a change. */
    public suspend fun refreshTier() {
        resolve(tiers.tierCache.read() ?: SubscriptionTier.FREE, refreshWhenFree = false)
    }

    /** This account's purchases, shared by every screen that reads or records them. */
    public val purchases: PurchaseSync get() = tiers.purchases

    public fun dismissClaimedPurchase() {
        _isPurchaseClaimedElsewhere.value = false
    }

    private suspend fun resolve(
        cachedTier: SubscriptionTier,
        refreshWhenFree: Boolean,
    ) {
        resolving.withLock {
            val resolved = tiers.resolve(cachedTier, refreshWhenFree)
            currentCoroutineContext().ensureActive()
            _subscriptionTier.value = resolved.tier
            tiers.tierCache.write(resolved.tier)
            if (resolved.claimedByAnother) _isPurchaseClaimedElsewhere.value = true
        }
    }

    /** Forces the gate to `NotRequired` once the wizard itself has finished - completion is best-effort, so this doesn't re-check the server. */
    public fun onOnboardingCompleted() {
        _onboardingPresentation.value = OnboardingPresentation.NotRequired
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
