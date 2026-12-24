package uk.towncrierapp.data.applications

import androidx.datastore.core.DataStore
import androidx.datastore.preferences.core.Preferences
import androidx.datastore.preferences.core.edit
import androidx.datastore.preferences.core.stringPreferencesKey
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.map
import uk.towncrierapp.domain.applications.ApplicationListPreferencesStore
import uk.towncrierapp.domain.applications.ApplicationSortOrder
import uk.towncrierapp.domain.watchzones.WatchZoneId
import java.io.IOException

private val APPLICATIONS_LIST_SORT_KEY = stringPreferencesKey("applicationsListSort")
private val LAST_SELECTED_ZONE_KEY = stringPreferencesKey("lastSelectedZone.applications")

public class DataStoreApplicationListPreferencesStore(
    private val dataStore: DataStore<Preferences>,
) : ApplicationListPreferencesStore {
    override suspend fun readSort(): ApplicationSortOrder? =
        dataStore.data
            .map { preferences -> preferences[APPLICATIONS_LIST_SORT_KEY]?.let(ApplicationSortOrder::fromWireValue) }
            .first()

    @Suppress("SwallowedException")
    // Best-effort: IO failures are swallowed because no caller handles them.
    override suspend fun writeSort(sort: ApplicationSortOrder) {
        try {
            dataStore.edit { preferences -> preferences[APPLICATIONS_LIST_SORT_KEY] = sort.wireValue }
        } catch (e: CancellationException) {
            throw e
        } catch (e: IOException) {
            // Swallowed: best-effort write.
        }
    }

    override suspend fun readLastSelectedZoneId(): WatchZoneId? =
        dataStore.data
            .map { preferences -> preferences[LAST_SELECTED_ZONE_KEY]?.let(::WatchZoneId) }
            .first()

    @Suppress("SwallowedException")
    override suspend fun writeLastSelectedZoneId(zoneId: WatchZoneId) {
        try {
            dataStore.edit { preferences -> preferences[LAST_SELECTED_ZONE_KEY] = zoneId.value }
        } catch (e: CancellationException) {
            throw e
        } catch (e: IOException) {
            // Swallowed: best-effort write.
        }
    }

    @Suppress("SwallowedException")
    override suspend fun clearLastSelectedZoneId() {
        try {
            dataStore.edit { preferences -> preferences.remove(LAST_SELECTED_ZONE_KEY) }
        } catch (e: CancellationException) {
            throw e
        } catch (e: IOException) {
            // Swallowed: best-effort write.
        }
    }
}
