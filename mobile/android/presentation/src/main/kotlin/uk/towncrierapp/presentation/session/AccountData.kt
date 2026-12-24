package uk.towncrierapp.presentation.session

import uk.towncrierapp.domain.applications.ApplicationCacheStore
import uk.towncrierapp.domain.applications.ApplicationListPreferencesStore
import uk.towncrierapp.domain.map.MapPreferencesStore
import uk.towncrierapp.domain.onboarding.OnboardingRepository
import uk.towncrierapp.domain.subscriptions.SubscriptionTierCache

/**
 * Everything held about an account outside its ViewModels, on disk or in memory. Device preferences such as
 * appearance do not belong here.
 */
public class AccountData(
    private val tierCache: SubscriptionTierCache,
    private val onboardingRepository: OnboardingRepository,
    private val applicationListPreferences: ApplicationListPreferencesStore,
    private val mapPreferences: MapPreferencesStore,
    private val applicationCache: ApplicationCacheStore,
    private val eraseOther: suspend () -> Unit = {},
) {
    public suspend fun erase() {
        tierCache.clear()
        onboardingRepository.setOnboardingComplete(false)
        applicationListPreferences.clearLastSelectedZoneId()
        mapPreferences.clearLastSelectedZoneId()
        applicationCache.invalidateAll()
        eraseOther()
    }
}
