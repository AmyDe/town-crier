package uk.towncrierapp.app

import kotlinx.coroutines.flow.first
import uk.towncrierapp.data.anonymous.DataStoreAnonymousAreaRepository
import uk.towncrierapp.domain.anonymous.anAnonymousArea

internal object DataStoreAnonymousAreaRepositorySeed : AccountSeed<DataStoreAnonymousAreaRepository> {
    override suspend fun write(store: DataStoreAnonymousAreaRepository) = store.save(anAnonymousArea())

    override suspend fun isErased(store: DataStoreAnonymousAreaRepository) = store.area.first() == null
}
