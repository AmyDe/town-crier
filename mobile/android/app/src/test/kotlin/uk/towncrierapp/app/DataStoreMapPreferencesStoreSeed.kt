package uk.towncrierapp.app

import uk.towncrierapp.data.map.DataStoreMapPreferencesStore
import uk.towncrierapp.domain.watchzones.WatchZoneId

internal object DataStoreMapPreferencesStoreSeed : AccountSeed<DataStoreMapPreferencesStore> {
    override suspend fun write(store: DataStoreMapPreferencesStore) = store.writeLastSelectedZoneId(WatchZoneId("wz-1"))

    override suspend fun isErased(store: DataStoreMapPreferencesStore) = store.readLastSelectedZoneId() == null
}
