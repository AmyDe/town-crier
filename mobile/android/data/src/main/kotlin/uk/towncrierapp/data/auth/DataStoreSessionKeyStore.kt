package uk.towncrierapp.data.auth

import androidx.datastore.core.DataStore
import androidx.datastore.preferences.core.Preferences
import androidx.datastore.preferences.core.edit
import androidx.datastore.preferences.core.stringPreferencesKey
import kotlinx.coroutines.flow.first
import uk.towncrierapp.domain.auth.SessionKeyStore

private val SESSION_KEY = stringPreferencesKey("sessionStateKey")

/** DataStore Preferences-backed [SessionKeyStore]. */
public class DataStoreSessionKeyStore(
    private val dataStore: DataStore<Preferences>,
) : SessionKeyStore {
    override suspend fun read(): String? = dataStore.data.first()[SESSION_KEY]

    override suspend fun write(key: String) {
        dataStore.edit { preferences -> preferences[SESSION_KEY] = key }
    }

    override suspend fun clear() {
        dataStore.edit { preferences -> preferences.remove(SESSION_KEY) }
    }
}
