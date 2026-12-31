package uk.towncrierapp.data.subscriptions

import androidx.datastore.core.DataStore
import androidx.datastore.preferences.core.Preferences
import androidx.datastore.preferences.core.edit
import androidx.datastore.preferences.core.stringPreferencesKey
import kotlinx.coroutines.flow.first
import uk.towncrierapp.domain.subscriptions.BoughtPlanStore
import uk.towncrierapp.domain.subscriptions.SubscriptionPeriod
import java.io.IOException

private val BOUGHT_PRO_PERIOD_KEY = stringPreferencesKey("boughtProPeriod")

/** DataStore Preferences-backed [BoughtPlanStore]. */
public class DataStoreBoughtPlanStore(
    private val dataStore: DataStore<Preferences>,
) : BoughtPlanStore {
    override suspend fun read(): SubscriptionPeriod? {
        val stored = dataStore.data.first()[BOUGHT_PRO_PERIOD_KEY]
        return SubscriptionPeriod.entries.firstOrNull { it.name == stored }
    }

    @Suppress("SwallowedException")
    override suspend fun write(period: SubscriptionPeriod) {
        try {
            dataStore.edit { it[BOUGHT_PRO_PERIOD_KEY] = period.name }
        } catch (e: IOException) {
            // Best-effort: without it both Pro subscriptions show as the current plan.
        }
    }

    override suspend fun clear() {
        dataStore.edit { it.remove(BOUGHT_PRO_PERIOD_KEY) }
    }
}
