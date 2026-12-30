package uk.towncrierapp.app

import kotlinx.coroutines.test.runTest
import org.junit.jupiter.api.Test
import org.junit.jupiter.api.io.TempDir
import uk.towncrierapp.data.applications.DataStoreApplicationListPreferencesStore
import uk.towncrierapp.data.auth.DataStoreSessionKeyStore
import uk.towncrierapp.data.map.DataStoreMapPreferencesStore
import uk.towncrierapp.data.onboarding.DataStoreOnboardingRepository
import uk.towncrierapp.data.subscriptions.DataStoreBoughtPlanStore
import uk.towncrierapp.data.subscriptions.DataStoreSubscriptionTierCache
import uk.towncrierapp.domain.auth.anAuthSession
import uk.towncrierapp.presentation.designsystem.Appearance
import uk.towncrierapp.presentation.session.SessionState
import java.io.File
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class AccountErasureTest {
    @TempDir
    lateinit var directory: File

    private val graph by lazy { testAppGraph(directory) }

    @Suppress("UNCHECKED_CAST")
    // The seed is named after its store's class.
    private fun seedFor(store: Any): AccountSeed<Any> {
        val name = "uk.towncrierapp.app.${store.javaClass.simpleName}Seed"
        val seed =
            checkNotNull(runCatching { Class.forName(name) }.getOrNull()) {
                "${store.javaClass.simpleName} holds account data but has no seed: add object $name"
            }
        return seed.getField("INSTANCE").get(null) as AccountSeed<Any>
    }

    private suspend fun endSession() {
        val signedIn = graph.sessionController.state.value as SessionState.SignedIn
        graph.sessionController.signedOut(signedIn.account)
    }

    @Test
    fun `every store holding account data is empty after sign-out`() =
        runTest {
            graph.sessionController.signedIn(anAuthSession())
            val stores = graph.storage.accountStores
            stores.forEach { store ->
                seedFor(store).write(store)
                assertFalse(seedFor(store).isErased(store), "the seed for ${store.javaClass.simpleName} wrote nothing")
            }

            endSession()

            stores.forEach { store ->
                assertTrue(seedFor(store).isErased(store), "${store.javaClass.simpleName} was not erased")
            }
        }

    @Test
    fun `the tier, onboarding and last-zone stores are registered as holding account data`() {
        val registered = graph.storage.accountStores.map { it.javaClass }

        val expected =
            listOf(
                DataStoreSubscriptionTierCache::class.java,
                DataStoreBoughtPlanStore::class.java,
                DataStoreApplicationListPreferencesStore::class.java,
                DataStoreMapPreferencesStore::class.java,
                DataStoreOnboardingRepository::class.java,
                DataStoreSessionKeyStore::class.java,
            )
        assertEquals(emptyList(), expected - registered.toSet())
    }

    @Test
    fun `sign-out lifts the review prompt suppression of the account that left`() =
        runTest {
            graph.sessionController.signedIn(anAuthSession())
            graph.reviewPrompt.tracker.suppressThisSession()

            endSession()

            assertFalse(graph.reviewPrompt.tracker.isSessionSuppressed)
        }

    @Test
    fun `the appearance setting survives sign-out`() =
        runTest {
            graph.sessionController.signedIn(anAuthSession())
            graph.settings.appearanceCoordinator.setAppearance(Appearance.Dark)

            endSession()
            graph.settings.appearanceCoordinator.load()

            assertEquals(Appearance.Dark, graph.settings.appearanceCoordinator.appearance.value)
        }
}
