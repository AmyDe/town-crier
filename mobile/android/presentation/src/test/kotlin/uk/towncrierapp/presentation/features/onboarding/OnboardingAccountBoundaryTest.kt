package uk.towncrierapp.presentation.features.onboarding

import androidx.lifecycle.ViewModelProvider
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import kotlinx.coroutines.test.runTest
import org.junit.jupiter.api.Test
import org.junit.jupiter.api.extension.ExtendWith
import uk.towncrierapp.domain.auth.aUserProfile
import uk.towncrierapp.domain.auth.anAuthSession
import uk.towncrierapp.domain.subscriptions.SubscriptionTier
import uk.towncrierapp.domain.watchzones.FakePostcodeGeocoder
import uk.towncrierapp.domain.watchzones.FakeWatchZoneRepository
import uk.towncrierapp.domain.watchzones.aCoordinate
import uk.towncrierapp.presentation.MainDispatcherExtension
import uk.towncrierapp.presentation.session.SessionHarness
import kotlin.test.assertEquals

@ExtendWith(MainDispatcherExtension::class)
class OnboardingAccountBoundaryTest {
    private val harness = SessionHarness()

    private fun wizard(): OnboardingViewModel {
        val factory =
            viewModelFactory {
                initializer {
                    OnboardingViewModel(
                        FakePostcodeGeocoder(Result.success(aCoordinate())),
                        FakeWatchZoneRepository(),
                        harness.onboarding,
                        SubscriptionTier.FREE,
                    )
                }
            }
        return ViewModelProvider.create(harness.account, factory)[OnboardingViewModel::class]
    }

    @Test
    fun `a second account in the same process starts a clean wizard`() =
        runTest {
            harness.controller.signedIn(anAuthSession(userProfile = aUserProfile(userId = "auth0|a")))
            wizard().apply {
                advance()
                updatePostcode("SW1A 1AA")
                submitPostcode()
                confirmRadius()
                completeOnboarding()
            }
            harness.controller.signedOut(harness.account)

            harness.controller.signedIn(anAuthSession(userProfile = aUserProfile(userId = "auth0|b")))

            assertEquals(OnboardingUiState(maxRadiusMetres = 2_000f), wizard().uiState.value)
        }
}
