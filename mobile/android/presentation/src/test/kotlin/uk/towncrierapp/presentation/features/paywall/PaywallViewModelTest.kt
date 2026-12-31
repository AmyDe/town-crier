package uk.towncrierapp.presentation.features.paywall

import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.awaitCancellation
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.test.advanceUntilIdle
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import org.junit.jupiter.api.extension.ExtendWith
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.auth.FakeAuthenticationService
import uk.towncrierapp.domain.notifications.FakeNotificationPermission
import uk.towncrierapp.domain.notifications.NotificationPermissionStatus
import uk.towncrierapp.domain.profile.FakeUserProfileRepository
import uk.towncrierapp.domain.profile.SubscriptionSource
import uk.towncrierapp.domain.profile.aServerProfile
import uk.towncrierapp.domain.subscriptions.FakeBoughtPlanStore
import uk.towncrierapp.domain.subscriptions.FakeSubscriptionServer
import uk.towncrierapp.domain.subscriptions.FakeSubscriptionStore
import uk.towncrierapp.domain.subscriptions.PlayProductIds
import uk.towncrierapp.domain.subscriptions.PurchaseSync
import uk.towncrierapp.domain.subscriptions.PurchaseVerdict
import uk.towncrierapp.domain.subscriptions.ReplacementMode
import uk.towncrierapp.domain.subscriptions.SubscriptionPeriod
import uk.towncrierapp.domain.subscriptions.SubscriptionTier
import uk.towncrierapp.domain.subscriptions.aLifetime
import uk.towncrierapp.domain.subscriptions.aProAnnual
import uk.towncrierapp.domain.subscriptions.aProMonthly
import uk.towncrierapp.domain.subscriptions.aPurchase
import uk.towncrierapp.domain.subscriptions.allPlans
import uk.towncrierapp.presentation.MainDispatcherExtension
import uk.towncrierapp.presentation.subscriptions.PaymentNotice
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

@OptIn(ExperimentalCoroutinesApi::class)
@ExtendWith(MainDispatcherExtension::class)
class PaywallViewModelTest {
    private val store = FakeSubscriptionStore(products = allPlans())
    private val server = FakeSubscriptionServer()
    private val profiles =
        FakeUserProfileRepository(
            fetchProfileResult = Result.success(aServerProfile(appAccountToken = "account-token")),
        )
    private val boughtPlans = FakeBoughtPlanStore()
    private val authentication = FakeAuthenticationService()
    private val permission = FakeNotificationPermission(NotificationPermissionStatus.NOT_DETERMINED)
    private val tier = MutableStateFlow(SubscriptionTier.FREE)
    private var announced = 0

    private fun aViewModel(): PaywallViewModel {
        val sync = PurchaseSync(store, server)
        return PaywallViewModel(
            PaywallCatalog(store, server, sync, profiles, boughtPlans),
            PurchaseFlow(store, sync, boughtPlans, authentication) { announced++ },
            permission,
            tier,
        )
    }

    private fun profile(
        source: SubscriptionSource,
        paidTier: SubscriptionTier = SubscriptionTier.PRO,
    ) {
        tier.value = paidTier
        profiles.fetchProfileResult = Result.success(aServerProfile(tier = paidTier, subscriptionSource = source))
    }

    private fun PaywallViewModel.buyable() =
        uiState.value.plans
            .filter { it.canBuy }
            .map { it.product }

    @Test
    fun `loads the plans with annual selected and its saving`() =
        runTest {
            val sut = aViewModel()

            sut.load()
            runCurrent()

            val state = sut.uiState.value
            assertFalse(state.isLoading)
            assertEquals(allPlans(), sut.buyable())
            assertEquals(aProAnnual(), state.selectedPro?.product)
            assertEquals(30, state.savingPercent)
            sut.selectPeriod(SubscriptionPeriod.MONTHLY)
            assertEquals(
                aProMonthly(),
                sut.uiState.value.selectedPro
                    ?.product,
            )
        }

    @Test
    fun `no products in Play shows the error state`() =
        runTest {
            store.products = emptyList()
            val sut = aViewModel()

            sut.load()
            runCurrent()

            assertTrue(sut.uiState.value.loadFailed)
            assertFalse(sut.uiState.value.isLoading)
        }

    @Test
    fun `buy buttons are hidden when the purchases held cannot be read`() =
        runTest {
            store.purchasesFailure = DomainError.PurchaseFailed
            val sut = aViewModel()

            sut.load()
            advanceUntilIdle()

            assertTrue(sut.buyable().isEmpty())
            assertTrue(sut.uiState.value.isSellingUnavailable)
        }

    @Test
    fun `no plan is sold while nothing says whose a purchase is`() =
        runTest {
            store.purchases = listOf(aPurchase(PlayProductIds.PERSONAL, accountId = "other"))
            server.verifyFailure = DomainError.NetworkUnavailable
            val sut = aViewModel()

            sut.load()
            advanceUntilIdle()

            assertTrue(sut.buyable().isEmpty())
            assertTrue(sut.uiState.value.isSellingUnavailable)
        }

    @Test
    fun `a failed purchases read is tried again, so an upgrade replaces the plan held`() =
        runTest {
            store.purchases = listOf(aPurchase(PlayProductIds.PERSONAL))
            var reads = 0
            store.beforePurchases = { if (++reads == 1) throw DomainError.PurchaseFailed }
            val sut = aViewModel()

            sut.load()
            advanceUntilIdle()
            sut.buy(aProMonthly())
            advanceUntilIdle()

            assertEquals(
                PlayProductIds.PERSONAL,
                store.purchaseCalls
                    .single()
                    .replacing
                    ?.oldProductId,
            )
        }

    @Test
    fun `two quick calls load the plans once`() =
        runTest {
            val gate = CompletableDeferred<Unit>()
            var loads = 0
            store.beforeProducts = {
                loads++
                gate.await()
            }
            val sut = aViewModel()

            sut.loadIfNeeded()
            sut.loadIfNeeded()
            gate.complete(Unit)
            advanceUntilIdle()

            assertEquals(1, loads)
        }

    @Test
    fun `a store that never answers shows the error state`() =
        runTest {
            store.beforeProducts = { awaitCancellation() }
            val sut = aViewModel()

            sut.load()
            advanceUntilIdle()

            assertTrue(sut.uiState.value.loadFailed)
        }

    @Test
    fun `a store that cannot be reached shows the error state and a retry can recover`() =
        runTest {
            store.productsFailure = DomainError.PurchaseFailed
            val sut = aViewModel()
            sut.load()
            runCurrent()
            assertTrue(sut.uiState.value.loadFailed)

            store.productsFailure = null
            sut.load()
            runCurrent()

            assertFalse(sut.uiState.value.loadFailed)
        }

    @Test
    fun `an App Store subscriber sees the plans with no buy buttons and a neutral notice`() =
        runTest {
            profile(SubscriptionSource.APPLE)
            val sut = aViewModel()

            sut.load()
            runCurrent()

            assertEquals(emptyList(), sut.buyable())
            assertEquals(4, sut.uiState.value.plans.size)
            assertEquals(PaymentNotice.APP_STORE, sut.uiState.value.notice)
        }

    @Test
    fun `a website subscriber is offered lifetime only`() =
        runTest {
            profile(SubscriptionSource.STRIPE)
            val sut = aViewModel()

            sut.load()
            runCurrent()

            assertEquals(listOf(aLifetime()), sut.buyable())
            assertEquals(PaymentNotice.WEBSITE, sut.uiState.value.notice)
        }

    @Test
    fun `a lifetime owner elsewhere sees Pro as current on every period and no buttons`() =
        runTest {
            profile(SubscriptionSource.STRIPE_LIFETIME)
            val sut = aViewModel()

            sut.load()
            runCurrent()

            val state = sut.uiState.value
            assertEquals(emptyList(), sut.buyable())
            assertTrue(state.proOptions.all { it.isCurrent })
            assertFalse(state.personal.single().isCurrent)
            assertEquals(SubscriptionPeriod.LIFETIME, state.selectedPeriod)
        }

    @Test
    fun `buy buttons are hidden while the server has Play billing off`() =
        runTest {
            server.playBillingAvailable = false
            val sut = aViewModel()

            sut.load()
            runCurrent()

            assertEquals(emptyList(), sut.buyable())
            assertTrue(sut.uiState.value.isSellingUnavailable)
        }

    @Test
    fun `buy buttons are hidden when verification answers billing unavailable`() =
        runTest {
            store.purchases = listOf(aPurchase(PlayProductIds.PERSONAL))
            server.verifyFailure = DomainError.BillingUnavailable
            val sut = aViewModel()

            sut.load()
            runCurrent()

            assertEquals(emptyList(), sut.buyable())
            assertTrue(sut.uiState.value.isSellingUnavailable)
        }

    @Test
    fun `buying sends the account token, records the purchase and announces it`() =
        runTest {
            val sut = aViewModel()
            sut.load()
            runCurrent()
            store.purchaseResult = aPurchase()

            sut.buy(aProAnnual())
            runCurrent()

            assertEquals("account-token", store.purchaseCalls.single().accountToken)
            assertNull(store.purchaseCalls.single().replacing)
            assertEquals(listOf(PlayProductIds.PRO to "play-token"), server.verifyCalls)
            assertEquals(1, authentication.refreshSessionCalls.size)
            assertEquals(1, announced)
            assertEquals(SubscriptionPeriod.ANNUAL, boughtPlans.period)
            assertTrue(
                sut.uiState.value.proOptions
                    .first { it.product == aProAnnual() }
                    .isCurrent,
            )
            assertTrue(sut.uiState.value.isNotificationPromptDue)
        }

    @Test
    fun `a missing account token does not block a sale`() =
        runTest {
            profiles.fetchProfileResult = Result.failure(DomainError.NetworkUnavailable)
            val sut = aViewModel()
            sut.load()
            runCurrent()

            sut.buy(aProAnnual())
            runCurrent()

            assertNull(store.purchaseCalls.single().accountToken)
        }

    @Test
    fun `changing plan replaces the current subscription`() =
        runTest {
            store.purchases = listOf(aPurchase(purchaseToken = "old", isAcknowledged = true))
            boughtPlans.period = SubscriptionPeriod.MONTHLY
            val sut = aViewModel()
            sut.load()
            runCurrent()

            sut.buy(aProAnnual())
            runCurrent()

            assertEquals(
                ReplacementMode.CHARGE_FULL_PRICE,
                store.purchaseCalls
                    .single()
                    .replacing
                    ?.mode,
            )
        }

    @Test
    fun `a change that waits for the period end is reported as scheduled`() =
        runTest {
            val sut = aViewModel()
            sut.load()
            runCurrent()

            sut.buy(aProMonthly())
            runCurrent()

            assertTrue(sut.uiState.value.isPlanChangeScheduled)
            assertEquals(0, announced)
        }

    @Test
    fun `a pending purchase shows the banner and grants nothing`() =
        runTest {
            val sut = aViewModel()
            sut.load()
            runCurrent()
            store.purchaseResult = aPurchase(isPending = true)

            sut.buy(aProAnnual())
            runCurrent()

            assertTrue(sut.uiState.value.isPurchasePending)
            assertEquals(emptyList(), server.verifyCalls)
            assertEquals(0, announced)
        }

    @Test
    fun `cancelling a purchase is silent`() =
        runTest {
            store.purchaseFailure = DomainError.PurchaseCancelled
            val sut = aViewModel()
            sut.load()
            runCurrent()

            sut.buy(aProAnnual())
            runCurrent()

            assertNull(sut.uiState.value.error)
            assertFalse(sut.uiState.value.isBusy)
        }

    @Test
    fun `a failed purchase shows its error`() =
        runTest {
            store.purchaseFailure = DomainError.PurchaseFailed
            val sut = aViewModel()
            sut.load()
            runCurrent()

            sut.buy(aProAnnual())
            runCurrent()

            assertEquals(DomainError.PurchaseFailed, sut.uiState.value.error)
        }

    @Test
    fun `a purchase owned by another account raises the alert`() =
        runTest {
            val sut = aViewModel()
            sut.load()
            runCurrent()
            store.purchaseResult = aPurchase()
            server.verdicts["play-token"] = PurchaseVerdict.CLAIMED

            sut.buy(aProAnnual())
            runCurrent()

            assertEquals(PaywallPrompt.CLAIMED_BY_ANOTHER_ACCOUNT, sut.uiState.value.prompt)
            assertFalse(sut.uiState.value.isNotificationPromptDue)
            sut.dismissPrompt()
            assertNull(sut.uiState.value.prompt)
        }

    @Test
    fun `buying lifetime over a renewing subscription asks to cancel it`() =
        runTest {
            store.purchases = listOf(aPurchase(purchaseToken = "sub", isAcknowledged = true))
            val sut = aViewModel()
            sut.load()
            runCurrent()
            store.purchaseResult = aPurchase(PlayProductIds.LIFETIME, "life")

            sut.buy(aLifetime())
            runCurrent()

            assertEquals(PaywallPrompt.CANCEL_OLD_SUBSCRIPTION, sut.uiState.value.prompt)
        }

    @Test
    fun `restoring with nothing to restore is silent`() =
        runTest {
            val sut = aViewModel()
            sut.load()
            runCurrent()

            sut.restore()
            runCurrent()

            assertNull(sut.uiState.value.error)
            assertNull(sut.uiState.value.prompt)
            assertEquals(0, announced)
        }

    @Test
    fun `restore reports a failure to reach the server`() =
        runTest {
            val sut = aViewModel()
            sut.load()
            runCurrent()
            store.purchases = listOf(aPurchase())
            server.verifyFailure = DomainError.NetworkUnavailable

            sut.restore()
            runCurrent()

            assertEquals(DomainError.NetworkUnavailable, sut.uiState.value.error)
        }

    @Test
    fun `restore reports an unreadable store`() =
        runTest {
            val sut = aViewModel()
            sut.load()
            runCurrent()
            store.purchasesFailure = DomainError.PurchaseFailed

            sut.restore()
            runCurrent()

            assertEquals(DomainError.RestoreFailed, sut.uiState.value.error)
        }
}
