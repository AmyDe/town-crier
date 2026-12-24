package uk.towncrierapp.presentation.session

import uk.towncrierapp.domain.applications.FakeApplicationCacheStore
import uk.towncrierapp.domain.applications.FakeApplicationListPreferencesStore
import uk.towncrierapp.domain.auth.FakeAccountErasureMarker
import uk.towncrierapp.domain.auth.FakeAuthenticationService
import uk.towncrierapp.domain.map.FakeMapPreferencesStore
import uk.towncrierapp.domain.onboarding.FakeOnboardingRepository
import uk.towncrierapp.domain.subscriptions.FakeSubscriptionTierCache
import uk.towncrierapp.presentation.sharing.PendingLinkHolder

internal class SessionHarness(
    val authService: FakeAuthenticationService = FakeAuthenticationService(),
) {
    val tierCache = FakeSubscriptionTierCache()
    val erasureMarker = FakeAccountErasureMarker()
    var otherErasureFailure: Exception? = null
    val onboarding = FakeOnboardingRepository()
    val listPreferences = FakeApplicationListPreferencesStore()
    val mapPreferences = FakeMapPreferencesStore()
    val applicationCache = FakeApplicationCacheStore()
    var otherErasures = 0
    val pendingLinks = PendingLinkHolder()
    val controller =
        SessionController(
            authService,
            pendingLinks,
            AccountData(tierCache, onboarding, listPreferences, mapPreferences, applicationCache, erasureMarker) {
                otherErasures++
                otherErasureFailure?.let { throw it }
            },
        )

    val account: AccountScope
        get() = (controller.state.value as SessionState.SignedIn).account
}
