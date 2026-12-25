package uk.towncrierapp.app

import uk.towncrierapp.data.auth.DataStoreSessionKeyStore

internal object DataStoreSessionKeyStoreSeed : AccountSeed<DataStoreSessionKeyStore> {
    override suspend fun write(store: DataStoreSessionKeyStore) = store.write("a-key")

    override suspend fun isErased(store: DataStoreSessionKeyStore) = store.read() == null
}
