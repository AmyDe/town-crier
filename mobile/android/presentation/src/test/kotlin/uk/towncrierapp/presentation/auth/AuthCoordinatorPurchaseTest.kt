package uk.towncrierapp.presentation.auth

import kotlinx.coroutines.test.runTest
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.auth.FakeAuthenticationService
import uk.towncrierapp.domain.onboarding.FakeOnboardingRepository
import uk.towncrierapp.domain.profile.FakeUserProfileRepository
import uk.towncrierapp.domain.profile.aServerProfile
import uk.towncrierapp.domain.subscriptions.FakeSubscriptionServer
import uk.towncrierapp.domain.subscriptions.FakeSubscriptionStore
import uk.towncrierapp.domain.subscriptions.FakeSubscriptionTierCache
import uk.towncrierapp.domain.subscriptions.PurchaseSync
import uk.towncrierapp.domain.subscriptions.PurchaseVerdict
import uk.towncrierapp.domain.subscriptions.SubscriptionTier
import uk.towncrierapp.domain.subscriptions.aPurchase
import uk.towncrierapp.domain.watchzones.FakeWatchZoneRepository
import uk.towncrierapp.domain.watchzones.aWatchZone
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class AuthCoordinatorPurchaseTest {
    private val store = FakeSubscriptionStore()
    private val server = FakeSubscriptionServer()
    private val profiles =
        FakeUserProfileRepository(
            fetchProfileResult = Result.success(aServerProfile(appAccountToken = "account-token")),
        )
    private val cache = FakeSubscriptionTierCache()

    /** Each coordinator is one signed-in account. */
    private fun aCoordinator(
        accountProfiles: FakeUserProfileRepository = profiles,
        accountCache: FakeSubscriptionTierCache = cache,
    ) = AuthCoordinator(
        aResolver(FakeAuthenticationService(), accountProfiles, accountCache, PurchaseSync(store, server)),
        FakeWatchZoneRepository(mutableListOf(aWatchZone())),
        FakeOnboardingRepository(),
    )

    @Test
    fun `a store purchase raises the tier above a server that has not caught up`() =
        runTest {
            store.purchases = listOf(aPurchase())
            val sut = aCoordinator()

            sut.onSignedIn()

            assertEquals(SubscriptionTier.PRO, sut.subscriptionTier.value)
            assertEquals(SubscriptionTier.PRO, cache.read())
        }

    @Test
    fun `an unacknowledged purchase is sent again on resume`() =
        runTest {
            store.purchases = listOf(aPurchase())
            server.verifyFailure = DomainError.NetworkUnavailable
            val sut = aCoordinator()
            sut.onSignedIn()

            server.verifyFailure = null
            sut.refreshTier()

            assertEquals(2, server.verifyCalls.size)
        }

    @Test
    fun `a pending purchase grants nothing until it completes`() =
        runTest {
            store.purchases = listOf(aPurchase(isPending = true))
            val sut = aCoordinator()
            sut.onSignedIn()
            assertEquals(SubscriptionTier.FREE, sut.subscriptionTier.value)

            store.purchases = listOf(aPurchase())
            sut.refreshTier()

            assertEquals(SubscriptionTier.PRO, sut.subscriptionTier.value)
        }

    @Test
    fun `a purchase owned by another account grants nothing and raises the alert`() =
        runTest {
            store.purchases = listOf(aPurchase())
            server.verdicts["play-token"] = PurchaseVerdict.CLAIMED
            val sut = aCoordinator()

            sut.onSignedIn()

            assertEquals(SubscriptionTier.FREE, sut.subscriptionTier.value)
            assertTrue(sut.isPurchaseClaimedElsewhere.value)
            sut.dismissClaimedPurchase()
            assertFalse(sut.isPurchaseClaimedElsewhere.value)
        }

    @Test
    fun `the next account on the device does not inherit the tier, even offline`() =
        runTest {
            store.purchases = listOf(aPurchase(accountId = "account-token", isAcknowledged = true))
            aCoordinator().onSignedIn()
            val other =
                FakeUserProfileRepository(
                    fetchProfileResult = Result.success(aServerProfile(appAccountToken = "other-token")),
                )
            server.verifyFailure = DomainError.NetworkUnavailable
            val sut = aCoordinator(other, FakeSubscriptionTierCache())

            sut.onSignedIn()

            assertEquals(SubscriptionTier.FREE, sut.subscriptionTier.value)
        }

    @Test
    fun `a refresh lowers the tier once the plan ends`() =
        runTest {
            store.purchases = listOf(aPurchase())
            val sut = aCoordinator()
            sut.onSignedIn()

            store.purchases = emptyList()
            sut.refreshTier()

            assertEquals(SubscriptionTier.FREE, sut.subscriptionTier.value)
        }
}
