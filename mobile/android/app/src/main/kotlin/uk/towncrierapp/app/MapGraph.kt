package uk.towncrierapp.app

import uk.towncrierapp.data.map.DataStoreMapPreferencesStore
import uk.towncrierapp.domain.map.MapPreferencesStore

internal class MapGraph(
    core: AppCore,
) {
    val preferencesStore: MapPreferencesStore =
        core.storage.accountStore(::DataStoreMapPreferencesStore) { clearLastSelectedZoneId() }
}
