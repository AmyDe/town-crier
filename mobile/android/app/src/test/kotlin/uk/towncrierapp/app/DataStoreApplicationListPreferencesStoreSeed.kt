package uk.towncrierapp.app

import uk.towncrierapp.data.applications.DataStoreApplicationListPreferencesStore
import uk.towncrierapp.domain.watchzones.WatchZoneId

internal object DataStoreApplicationListPreferencesStoreSeed : AccountSeed<DataStoreApplicationListPreferencesStore> {
    override suspend fun write(store: DataStoreApplicationListPreferencesStore) =
        store.writeLastSelectedZoneId(WatchZoneId("wz-1"))

    override suspend fun isErased(store: DataStoreApplicationListPreferencesStore) =
        store.readLastSelectedZoneId() == null
}
