package uk.towncrierapp.domain.subscriptions

import kotlinx.coroutines.awaitCancellation
import kotlinx.coroutines.test.runTest
import uk.towncrierapp.domain.auth.DomainError
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class PurchaseSyncTest {
    private val store = FakeSubscriptionStore()
    private val server = FakeSubscriptionServer()
    private val sync = PurchaseSync(store, server)

    private suspend fun run(
        accountToken: String? = "account-token",
        userAsked: Boolean = false,
    ) = sync.run(accountToken, userAsked)

    @Test
    fun `an unacknowledged purchase is sent again until the server accepts it`() =
        runTest {
            store.purchases = listOf(aPurchase(purchaseToken = "t1"))
            server.verifyFailure = DomainError.NetworkUnavailable

            run()
            server.verifyFailure = null
            run()

            assertEquals(List(2) { PlayProductIds.PRO to "t1" }, server.verifyCalls)
        }

    @Test
    fun `a store that does not answer is given up on`() =
        runTest {
            store.beforePurchases = { awaitCancellation() }

            assertFalse(run().storeRead)
        }

    @Test
    fun `an unanswered purchase of another account is not owned`() =
        runTest {
            store.purchases = listOf(aPurchase(accountId = "other"))
            server.verifyFailure = DomainError.NetworkUnavailable

            val result = run()

            assertTrue(result.owned.isEmpty())
            assertTrue(result.unconfirmed)
            assertTrue(sync.owned().isEmpty())
        }

    @Test
    fun `an unanswered purchase of this account is still owned`() =
        runTest {
            store.purchases = listOf(aPurchase())
            server.verifyFailure = DomainError.NetworkUnavailable

            val result = run()

            assertEquals(store.purchases, result.owned)
            assertFalse(result.unconfirmed)
            assertEquals(store.purchases, sync.owned())
        }

    @Test
    fun `a purchase the server accepted stays owned without an account id`() =
        runTest {
            store.purchases = listOf(aPurchase(accountId = null))

            run()

            assertEquals(store.purchases, sync.owned())
        }

    @Test
    fun `a pending purchase of another account is not owned`() =
        runTest {
            store.purchases = listOf(aPurchase(accountId = "other", isPending = true))

            val result = run()

            assertTrue(result.owned.isEmpty())
            assertTrue(result.unconfirmed)
        }

    @Test
    fun `an accepted purchase grants its tier`() =
        runTest {
            store.purchases = listOf(aPurchase(PlayProductIds.PERSONAL))

            assertEquals(SubscriptionTier.PERSONAL, run().tier)
        }

    @Test
    fun `pending and suspended purchases are not sent and grant nothing`() =
        runTest {
            store.purchases =
                listOf(
                    aPurchase(purchaseToken = "p", isPending = true),
                    aPurchase(purchaseToken = "s", isSuspended = true),
                )

            val result = run()

            assertEquals(SubscriptionTier.FREE, result.tier)
            assertEquals(emptyList(), server.verifyCalls)
        }

    @Test
    fun `a pending purchase that completes is sent and grants its tier`() =
        runTest {
            store.purchases = listOf(aPurchase(isPending = true))
            run()

            store.purchases = listOf(aPurchase())
            val result = run()

            assertEquals(SubscriptionTier.PRO, result.tier)
            assertEquals(1, server.verifyCalls.size)
        }

    @Test
    fun `a purchase owned by another account grants nothing and is reported once`() =
        runTest {
            store.purchases = listOf(aPurchase(purchaseToken = "theirs"))
            server.verdicts["theirs"] = PurchaseVerdict.CLAIMED

            val first = run()
            val second = run()

            assertTrue(first.claimedByAnother)
            assertFalse(second.claimedByAnother)
            assertEquals(SubscriptionTier.FREE, first.tier)
            assertEquals(emptyList(), second.owned)
            assertEquals(1, server.verifyCalls.size)
        }

    @Test
    fun `a claimed purchase is checked and reported again when the user asks`() =
        runTest {
            store.purchases = listOf(aPurchase(purchaseToken = "theirs"))
            server.verdicts["theirs"] = PurchaseVerdict.CLAIMED
            run()

            val restored = run(userAsked = true)

            assertTrue(restored.claimedByAnother)
            assertEquals(2, server.verifyCalls.size)
        }

    @Test
    fun `an old acknowledged purchase of another account is dropped without an alert`() =
        runTest {
            store.purchases = listOf(aPurchase(isAcknowledged = true))
            server.verdicts["play-token"] = PurchaseVerdict.CLAIMED

            val result = run()

            assertFalse(result.claimedByAnother)
            assertEquals(SubscriptionTier.FREE, result.tier)
        }

    @Test
    fun `an inactive purchase grants nothing`() =
        runTest {
            store.purchases = listOf(aPurchase())
            server.verdicts["play-token"] = PurchaseVerdict.INACTIVE

            assertEquals(SubscriptionTier.FREE, run().tier)
        }

    @Test
    fun `an unavailable server keeps the grant for this account's own purchase`() =
        runTest {
            store.purchases = listOf(aPurchase())
            server.verifyFailure = DomainError.BillingUnavailable

            val result = run()

            assertEquals(SubscriptionTier.PRO, result.tier)
            assertEquals(DomainError.BillingUnavailable, result.failure)
        }

    @Test
    fun `an unconfirmed purchase made for another account grants nothing`() =
        runTest {
            store.purchases =
                listOf(
                    aPurchase(purchaseToken = "other", accountId = "someone-else"),
                    aPurchase(purchaseToken = "unmarked", accountId = null),
                )
            server.verifyFailure = DomainError.NetworkUnavailable

            assertEquals(SubscriptionTier.FREE, run().tier)
            assertEquals(SubscriptionTier.FREE, run(accountToken = null).tier)
        }

    @Test
    fun `a purchase made in this session is granted without an account id`() =
        runTest {
            store.purchases = listOf(aPurchase(accountId = null))
            server.verifyFailure = DomainError.NetworkUnavailable
            sync.boughtHere("play-token")

            assertEquals(SubscriptionTier.PRO, run(accountToken = null).tier)
        }

    @Test
    fun `an unreadable store changes nothing and sends nothing`() =
        runTest {
            store.purchasesFailure = DomainError.PurchaseFailed

            val result = run()

            assertEquals(SubscriptionTier.FREE, result.tier)
            assertFalse(result.storeRead)
            assertEquals(emptyList(), server.verifyCalls)
        }

    @Test
    fun `a product this build does not sell is ignored`() =
        runTest {
            store.purchases = listOf(aPurchase("uk.towncrierapp.other"))

            assertEquals(SubscriptionTier.FREE, run().tier)
            assertEquals(emptyList(), server.verifyCalls)
        }
}
