package uk.towncrierapp.app

import uk.towncrierapp.data.onboarding.DataStoreOnboardingRepository

internal object DataStoreOnboardingRepositorySeed : AccountSeed<DataStoreOnboardingRepository> {
    override suspend fun write(store: DataStoreOnboardingRepository) = store.setOnboardingComplete(true)

    override suspend fun isErased(store: DataStoreOnboardingRepository) = !store.isOnboardingComplete()
}
