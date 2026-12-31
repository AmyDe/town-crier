package uk.towncrierapp.presentation.session

import androidx.lifecycle.ViewModelProvider
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import kotlinx.coroutines.test.runTest
import org.junit.jupiter.api.Test
import org.junit.jupiter.api.extension.ExtendWith
import uk.towncrierapp.domain.applications.FakeNotificationStateRepository
import uk.towncrierapp.domain.applications.FakePlanningApplicationRepository
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.auth.aUserProfile
import uk.towncrierapp.domain.auth.anAuthSession
import uk.towncrierapp.domain.profile.FakeUserProfileRepository
import uk.towncrierapp.domain.profile.aServerProfile
import uk.towncrierapp.domain.subscriptions.SubscriptionTier
import uk.towncrierapp.domain.watchzones.FakeWatchZoneRepository
import uk.towncrierapp.domain.watchzones.aWatchZone
import uk.towncrierapp.presentation.MainDispatcherExtension
import uk.towncrierapp.presentation.auth.AuthCoordinator
import uk.towncrierapp.presentation.auth.OnboardingPresentation
import uk.towncrierapp.presentation.auth.aResolver
import uk.towncrierapp.presentation.features.applicationlist.ApplicationListViewModel
import kotlin.test.assertEquals
import kotlin.test.assertNotSame
import kotlin.test.assertTrue

@ExtendWith(MainDispatcherExtension::class)
class AccountBoundaryTest {
    private val harness = SessionHarness()
    private val zones = FakeWatchZoneRepository(mutableListOf(aWatchZone(name = "A's house")))
    private val profiles =
        FakeUserProfileRepository(ensureProfileResult = Result.success(aServerProfile(tier = SubscriptionTier.PRO)))

    private fun accountViewModel(): AccountViewModel {
        val factory =
            viewModelFactory {
                initializer {
                    AccountViewModel(
                        AuthCoordinator(
                            aResolver(harness.authService, profiles, harness.tierCache),
                            zones,
                            harness.onboarding,
                        ),
                    )
                }
            }
        return ViewModelProvider.create(harness.account, factory)[AccountViewModel::class]
    }

    private fun applicationList(): ApplicationListViewModel {
        val factory =
            viewModelFactory {
                initializer {
                    ApplicationListViewModel(
                        FakePlanningApplicationRepository(),
                        zones,
                        FakeNotificationStateRepository(),
                        harness.listPreferences,
                    )
                }
            }
        return ViewModelProvider.create(harness.account, factory)[ApplicationListViewModel::class]
    }

    private fun sessionFor(userId: String) = anAuthSession(userProfile = aUserProfile(userId = userId))

    @Test
    fun `the next account sees none of the first account's tier, zones or onboarding state`() =
        runTest {
            harness.controller.signedIn(sessionFor("auth0|a"))
            harness.onboarding.complete = true
            val coordinatorA = accountViewModel().coordinator
            val listA = applicationList().also { it.load() }
            assertEquals(SubscriptionTier.PRO, coordinatorA.subscriptionTier.value)
            assertEquals(
                listOf("A's house"),
                listA.uiState.value.zones
                    .map { it.name },
            )

            harness.controller.signedOut(harness.account)
            zones.stored = mutableListOf()
            profiles.ensureProfileResult = Result.failure(DomainError.NetworkUnavailable)
            harness.controller.signedIn(sessionFor("auth0|b"))
            val coordinatorB = accountViewModel().coordinator
            val listB = applicationList()

            assertNotSame(listA, listB)
            assertTrue(
                listB.uiState.value.zones
                    .isEmpty(),
            )
            assertEquals(SubscriptionTier.FREE, coordinatorB.subscriptionTier.value)
            assertEquals(OnboardingPresentation.Required, coordinatorB.onboardingPresentation.value)
        }

    @Test
    fun `the signed-in sequence runs once however often the screen is rebuilt`() =
        runTest {
            harness.controller.signedIn(sessionFor("auth0|a"))

            accountViewModel()
            accountViewModel()

            assertEquals(1, profiles.ensureProfileCalls.size)
        }
}
