package uk.towncrierapp.data.auth

import androidx.datastore.core.DataStore
import androidx.datastore.preferences.core.Preferences
import androidx.datastore.preferences.core.booleanPreferencesKey
import androidx.datastore.preferences.core.edit
import kotlinx.coroutines.flow.first
import uk.towncrierapp.domain.auth.AccountErasureMarker

private val ERASURE_PENDING_KEY = booleanPreferencesKey("accountErasurePending")

/** DataStore Preferences-backed [AccountErasureMarker]. */
public class DataStoreAccountErasureMarker(
    private val dataStore: DataStore<Preferences>,
) : AccountErasureMarker {
    override suspend fun isErasurePending(): Boolean = dataStore.data.first()[ERASURE_PENDING_KEY] ?: false

    override suspend fun setErasurePending(pending: Boolean) {
        dataStore.edit { preferences -> preferences[ERASURE_PENDING_KEY] = pending }
    }
}
