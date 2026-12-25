package uk.towncrierapp.app

import androidx.datastore.core.DataStore
import androidx.datastore.preferences.core.Preferences
import uk.towncrierapp.data.auth.DataStoreAccountErasureMarker
import uk.towncrierapp.presentation.session.AccountData

/**
 * The only way to the preferences file, so that every store built on it declares whether it holds account data.
 */
internal class LocalStorage(
    private val preferences: DataStore<Preferences>,
) {
    val accountData = AccountData(DataStoreAccountErasureMarker(preferences))

    private val registeredAccountStores = mutableListOf<Any>()

    /** Every store built with [accountStore]. */
    val accountStores: List<Any> get() = registeredAccountStores

    /**
     * A store holding data about the signed-in account. [erase] runs at every account boundary, or only when a
     * session ends if [keptAtSignIn].
     */
    fun <S : Any> accountStore(
        create: (DataStore<Preferences>) -> S,
        keptAtSignIn: Boolean = false,
        erase: suspend S.() -> Unit,
    ): S {
        val store = create(preferences)
        registeredAccountStores += store
        if (keptAtSignIn) {
            accountData.registerAtSessionEnd { store.erase() }
        } else {
            accountData.register { store.erase() }
        }
        return store
    }

    /** A store holding settings of this install, which outlive any account. */
    fun <S : Any> deviceStore(create: (DataStore<Preferences>) -> S): S = create(preferences)
}
