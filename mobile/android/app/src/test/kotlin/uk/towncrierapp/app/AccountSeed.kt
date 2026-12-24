package uk.towncrierapp.app

/**
 * How [AccountErasureTest] fills one account store and sees that it is empty again. Each account store has an
 * `object <StoreClassName>Seed` implementing this, in its own file.
 */
internal interface AccountSeed<S : Any> {
    suspend fun write(store: S)

    suspend fun isErased(store: S): Boolean
}
