package uk.towncrierapp.presentation.session

import androidx.lifecycle.ViewModelProvider
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import kotlinx.coroutines.test.runTest
import org.junit.jupiter.api.Test
import org.junit.jupiter.api.extension.ExtendWith
import uk.towncrierapp.domain.applications.aPlanningApplication
import uk.towncrierapp.domain.auth.aUserProfile
import uk.towncrierapp.domain.auth.anAuthSession
import uk.towncrierapp.domain.watchzones.aWatchZone
import uk.towncrierapp.presentation.MainDispatcherExtension
import kotlin.test.assertEquals
import kotlin.test.assertNull

@ExtendWith(MainDispatcherExtension::class)
class AccountEntitiesTest {
    private fun AccountScope.entities(): AccountEntities =
        ViewModelProvider.create(this, viewModelFactory { initializer { AccountEntities() } })[AccountEntities::class]

    @Test
    fun `an entity handed on is found again by its id`() {
        val entities = AccountEntities()
        val application = aPlanningApplication()
        val zone = aWatchZone()

        entities.remember(application)
        entities.remember(zone)

        assertEquals(application, entities.application(application.id))
        assertEquals(zone, entities.zone(zone.id))
    }

    @Test
    fun `nothing handed on in one account is there once it ends`() =
        runTest {
            val harness = SessionHarness()
            harness.controller.signedIn(anAuthSession(userProfile = aUserProfile(userId = "auth0|a")))
            val account = harness.account
            val entities = account.entities()
            entities.remember(aPlanningApplication())
            entities.remember(aWatchZone())

            harness.controller.signedOut(account)

            assertNull(entities.application(aPlanningApplication().id))
            assertNull(entities.zone(aWatchZone().id))
        }
}
