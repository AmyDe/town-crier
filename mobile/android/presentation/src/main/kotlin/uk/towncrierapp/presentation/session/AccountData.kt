package uk.towncrierapp.presentation.session

import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.withContext
import uk.towncrierapp.domain.applications.ApplicationCacheStore
import uk.towncrierapp.domain.applications.ApplicationListPreferencesStore
import uk.towncrierapp.domain.auth.AccountErasureMarker
import uk.towncrierapp.domain.map.MapPreferencesStore
import uk.towncrierapp.domain.onboarding.OnboardingRepository
import uk.towncrierapp.domain.subscriptions.SubscriptionTierCache

/**
 * Everything held about an account outside its ViewModels, on disk or in memory. Device preferences such as
 * appearance do not belong here.
 */
@Suppress("LongParameterList")
// One parameter per store that holds account data.
public class AccountData(
    private val tierCache: SubscriptionTierCache,
    private val onboardingRepository: OnboardingRepository,
    private val applicationListPreferences: ApplicationListPreferencesStore,
    private val mapPreferences: MapPreferencesStore,
    private val applicationCache: ApplicationCacheStore,
    private val erasureMarker: AccountErasureMarker,
    private val eraseOther: suspend () -> Unit = {},
) {
    /**
     * Runs every step even if earlier ones fail, and does not throw. A failure leaves the erasure pending for
     * [eraseIfPending], including across process death.
     */
    public suspend fun erase() {
        withContext(NonCancellable) {
            attempt { erasureMarker.setErasurePending(true) }
            val steps: List<suspend () -> Unit> =
                listOf(
                    { tierCache.clear() },
                    { onboardingRepository.setOnboardingComplete(false) },
                    { applicationListPreferences.clearLastSelectedZoneId() },
                    { mapPreferences.clearLastSelectedZoneId() },
                    { applicationCache.invalidateAll() },
                    eraseOther,
                )
            var erasedEverything = true
            for (step in steps) {
                erasedEverything = attempt(step) && erasedEverything
            }
            if (erasedEverything) attempt { erasureMarker.setErasurePending(false) }
        }
    }

    /** Finishes an erasure that did not complete. An unreadable marker counts as pending. */
    public suspend fun eraseIfPending() {
        var pending = true
        attempt { pending = erasureMarker.isErasurePending() }
        if (pending) erase()
    }

    @Suppress("SwallowedException", "TooGenericExceptionCaught")
    // Nothing above can act on a failed step, and it must not stop the others or crash the app.
    private suspend fun attempt(step: suspend () -> Unit): Boolean =
        try {
            step()
            true
        } catch (e: Exception) {
            currentCoroutineContext().ensureActive()
            false
        }
}
