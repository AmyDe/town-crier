package uk.towncrierapp.app

import uk.towncrierapp.data.onboarding.DataStoreOnboardingRepository
import uk.towncrierapp.domain.onboarding.OnboardingRepository

internal class OnboardingGraph(
    core: AppCore,
) {
    val repository: OnboardingRepository =
        core.storage.accountStore(::DataStoreOnboardingRepository) { setOnboardingComplete(false) }
}
