package uk.towncrierapp.data.subscriptions

import kotlinx.coroutines.test.runTest
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.subscriptions.PlayProductIds
import uk.towncrierapp.domain.subscriptions.Replacement
import uk.towncrierapp.domain.subscriptions.ReplacementMode
import uk.towncrierapp.domain.subscriptions.SubscriptionPeriod
import uk.towncrierapp.domain.subscriptions.SubscriptionProduct
import uk.towncrierapp.domain.subscriptions.SubscriptionTier
import uk.towncrierapp.domain.subscriptions.aLifetime
import uk.towncrierapp.domain.subscriptions.aProAnnual
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertNull

private fun phase(
    price: String,
    micros: Long,
    period: String,
    cycles: Int = 0,
) = GatewayPhase(price, micros, "GBP", period, cycles)

private fun baseOffer(
    basePlan: String,
    price: String,
    micros: Long,
    period: String,
) = GatewayOffer("base-$basePlan", basePlan, null, listOf(phase(price, micros, period)))

private fun trialOffer(
    basePlan: String,
    price: String,
    micros: Long,
    period: String,
    trial: String,
) = GatewayOffer(
    "trial-$basePlan",
    basePlan,
    "free-trial",
    listOf(phase("Free", 0, trial, 1), phase(price, micros, period)),
)

class PlaySubscriptionStoreTest {
    private val gateway = FakeBillingGateway()
    private val store = PlaySubscriptionStore(gateway)

    private fun sellPro(vararg offers: GatewayOffer) {
        gateway.subscriptionProducts = listOf(GatewayProduct(PlayProductIds.PRO, offers.toList()))
    }

    private val annualBase = baseOffer("annual", "£49.99", 49_990_000, "P1Y")

    @Test
    fun `each base plan and the lifetime product become one plan each`() =
        runTest {
            sellPro(baseOffer("monthly", "£5.99", 5_990_000, "P1M"), annualBase)
            gateway.oneTimeProducts =
                listOf(
                    GatewayProduct(
                        PlayProductIds.LIFETIME,
                        listOf(GatewayOffer(null, null, null, listOf(phase("£69.99", 69_990_000, "")))),
                    ),
                )

            val plans = store.products()

            assertEquals(
                listOf(SubscriptionPeriod.MONTHLY, SubscriptionPeriod.ANNUAL, SubscriptionPeriod.LIFETIME),
                plans.map { it.period },
            )
            assertEquals(List(3) { SubscriptionTier.PRO }, plans.map { it.tier })
            assertEquals(
                listOf(
                    listOf(PlayProductIds.PERSONAL, PlayProductIds.PRO) to true,
                    listOf(PlayProductIds.LIFETIME) to false,
                ),
                gateway.productQueries,
            )
        }

    @Test
    fun `an eligible user sees the trial and the price after it`() =
        runTest {
            sellPro(annualBase, trialOffer("annual", "£49.99", 49_990_000, "P1Y", "P1W"))

            val plan = store.products().single()

            assertEquals(
                SubscriptionProduct(
                    PlayProductIds.PRO,
                    "annual",
                    SubscriptionTier.PRO,
                    SubscriptionPeriod.ANNUAL,
                    "£49.99",
                    49_990_000,
                    "GBP",
                    trialDays = 7,
                ),
                plan,
            )
        }

    @Test
    fun `an ineligible user sees no trial`() =
        runTest {
            sellPro(annualBase)

            assertNull(store.products().single().trialDays)
        }

    @Test
    fun `no products in Play gives an empty list and an unreachable Play fails`() =
        runTest {
            assertEquals(emptyList(), store.products())

            gateway.subscriptionProducts = null
            assertFailsWith<DomainError.PurchaseFailed> { store.products() }
        }

    @Test
    fun `purchases of both kinds are read and an unreadable store fails`() =
        runTest {
            gateway.subscriptionPurchases = listOf(aGatewayPurchase(PlayProductIds.PRO, "sub"))
            gateway.oneTimePurchases = listOf(aGatewayPurchase(PlayProductIds.LIFETIME, "life", pending = true))

            val purchases = store.purchases()

            assertEquals(listOf("sub", "life"), purchases.map { it.purchaseToken })
            assertEquals(listOf(false, true), purchases.map { it.isPending })
            assertEquals("account", purchases.first().accountId)

            gateway.oneTimePurchases = null
            assertFailsWith<DomainError.PurchaseFailed> { store.purchases() }
        }

    @Test
    fun `buying launches the eligible offer with the account id and replacement`() =
        runTest {
            sellPro(annualBase, trialOffer("annual", "£49.99", 49_990_000, "P1Y", "P1W"))
            gateway.result = GatewayResult.Completed(listOf(aGatewayPurchase(PlayProductIds.PRO, "new")))

            val bought =
                store.purchase(
                    aProAnnual(),
                    "account",
                    Replacement(PlayProductIds.PERSONAL, "old", ReplacementMode.CHARGE_PRORATED_PRICE),
                )

            assertEquals("new", bought?.purchaseToken)
            assertEquals(
                listOf(
                    GatewayLaunch(
                        PlayProductIds.PRO,
                        "trial-annual",
                        "account",
                        PlayProductIds.PERSONAL,
                        "old",
                        ReplacementMode.CHARGE_PRORATED_PRICE,
                    ),
                ),
                gateway.launches,
            )
        }

    @Test
    fun `a missing account token does not block the sale`() =
        runTest {
            gateway.oneTimeProducts =
                listOf(
                    GatewayProduct(
                        PlayProductIds.LIFETIME,
                        listOf(GatewayOffer("once", null, null, listOf(phase("£69.99", 69_990_000, "")))),
                    ),
                )

            store.purchase(aLifetime(), accountToken = null)

            assertNull(gateway.launches.single().accountId)
        }

    @Test
    fun `a change that waits for the period end returns no purchase`() =
        runTest {
            sellPro(annualBase)

            assertNull(store.purchase(aProAnnual(), "account"))
        }

    @Test
    fun `cancelling, failing and a vanished plan are different errors`() =
        runTest {
            sellPro(annualBase)

            gateway.result = GatewayResult.Cancelled
            assertFailsWith<DomainError.PurchaseCancelled> { store.purchase(aProAnnual(), null) }
            gateway.result = GatewayResult.Failed
            assertFailsWith<DomainError.PurchaseFailed> { store.purchase(aProAnnual(), null) }
            sellPro()
            assertFailsWith<DomainError.ProductNotFound> { store.purchase(aProAnnual(), null) }
        }

    private fun aGatewayPurchase(
        productId: String,
        token: String,
        pending: Boolean = false,
    ) = GatewayPurchase(productId, token, "account", pending, false, false, true)
}
