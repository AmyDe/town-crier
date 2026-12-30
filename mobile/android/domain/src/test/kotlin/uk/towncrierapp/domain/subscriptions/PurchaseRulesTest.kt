package uk.towncrierapp.domain.subscriptions

import uk.towncrierapp.domain.profile.SubscriptionSource
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

class PurchaseRulesTest {
    private fun buyable(
        source: SubscriptionSource? = null,
        profileKnown: Boolean = true,
        tier: SubscriptionTier = SubscriptionTier.FREE,
        purchases: List<StorePurchase> = emptyList(),
    ) = allPlans().filter { Buyer(source, profileKnown, tier, purchases).canBuy(it) }

    @Test
    fun `a free user can buy every plan`() {
        assertEquals(allPlans(), buyable())
    }

    @Test
    fun `someone who pays elsewhere is offered no buy buttons`() {
        for (source in listOf(SubscriptionSource.APPLE, SubscriptionSource.ELSEWHERE)) {
            assertEquals(emptyList(), buyable(source, tier = SubscriptionTier.PERSONAL), source.name)
        }
    }

    @Test
    fun `a website subscriber can buy only lifetime`() {
        assertEquals(listOf(aLifetime()), buyable(SubscriptionSource.STRIPE, tier = SubscriptionTier.PRO))
    }

    @Test
    fun `a lifetime owner is offered no buy buttons`() {
        for (source in listOf(
            SubscriptionSource.APPLE_LIFETIME,
            SubscriptionSource.STRIPE_LIFETIME,
            SubscriptionSource.GOOGLE_LIFETIME,
        )) {
            assertEquals(emptyList(), buyable(source, tier = SubscriptionTier.PRO), source.name)
        }
        assertEquals(emptyList(), buyable(purchases = listOf(aPurchase(PlayProductIds.LIFETIME))))
    }

    @Test
    fun `offer codes and admin grants do not limit the offer`() {
        assertEquals(allPlans(), buyable(SubscriptionSource.OFFER_CODE, tier = SubscriptionTier.PRO))
        assertEquals(allPlans(), buyable(SubscriptionSource.ADMIN, tier = SubscriptionTier.PRO))
    }

    @Test
    fun `a Google subscriber whose plan this device does not hold can buy only lifetime`() {
        assertEquals(listOf(aLifetime()), buyable(SubscriptionSource.GOOGLE, tier = SubscriptionTier.PRO))
        assertEquals(
            allPlans(),
            buyable(SubscriptionSource.GOOGLE, tier = SubscriptionTier.PRO, purchases = listOf(aPurchase())),
        )
    }

    @Test
    fun `an unread profile does not block a sale to a free user`() {
        assertEquals(allPlans(), buyable(profileKnown = false))
    }

    @Test
    fun `an unread profile hides buy buttons from a paid user Play knows nothing about`() {
        assertEquals(emptyList(), buyable(profileKnown = false, tier = SubscriptionTier.PRO))
    }

    @Test
    fun `a pending purchase removes the buttons for that product only`() {
        val offered = buyable(purchases = listOf(aPurchase(isPending = true)))

        assertEquals(listOf(aPersonalMonthly(), aLifetime()), offered)
    }

    @Test
    fun `replacement modes follow the direction of the change`() {
        val personal = listOf(aPurchase(PlayProductIds.PERSONAL, "old"))
        val pro = listOf(aPurchase(PlayProductIds.PRO, "old"))

        assertEquals(
            Replacement(PlayProductIds.PERSONAL, "old", ReplacementMode.CHARGE_PRORATED_PRICE),
            replacementFor(aProMonthly(), personal),
        )
        assertEquals(ReplacementMode.CHARGE_PRORATED_PRICE, replacementFor(aProAnnual(), personal)?.mode)
        assertEquals(ReplacementMode.CHARGE_FULL_PRICE, replacementFor(aProAnnual(), pro)?.mode)
        assertEquals(ReplacementMode.WITHOUT_PRORATION, replacementFor(aProMonthly(), pro)?.mode)
        assertEquals(ReplacementMode.DEFERRED, replacementFor(aPersonalMonthly(), pro)?.mode)
    }

    @Test
    fun `lifetime, a first purchase and a suspended or pending plan replace nothing`() {
        assertNull(replacementFor(aLifetime(), listOf(aPurchase())))
        assertNull(replacementFor(aProAnnual(), emptyList()))
        assertNull(replacementFor(aProAnnual(), listOf(aPurchase(isPending = true))))
        assertNull(replacementFor(aProAnnual(), listOf(aPurchase(isSuspended = true))))
    }

    @Test
    fun `the current plan is the period bought on this device`() {
        val pro = listOf(aPurchase())

        assertTrue(isCurrentPlan(aProAnnual(), pro, SubscriptionPeriod.ANNUAL))
        assertFalse(isCurrentPlan(aProMonthly(), pro, SubscriptionPeriod.ANNUAL))
        assertFalse(isCurrentPlan(aPersonalMonthly(), pro, null))
    }

    @Test
    fun `an unknown period marks both Pro subscriptions as current`() {
        val pro = listOf(aPurchase())

        assertTrue(isCurrentPlan(aProAnnual(), pro, null))
        assertTrue(isCurrentPlan(aProMonthly(), pro, null))
        assertFalse(isCurrentPlan(aLifetime(), pro, null))
    }

    @Test
    fun `annual saving compares with twelve monthly payments`() {
        assertEquals(30, annualSavingPercent(listOf(aProMonthly(), aProAnnual())))
        assertNull(annualSavingPercent(listOf(aProAnnual())))
        assertNull(annualSavingPercent(listOf(aProMonthly(), aProAnnual().copy(priceMicros = 71_880_000))))
    }

    @Test
    fun `Google and unknown sources are read from the wire`() {
        assertEquals(SubscriptionSource.GOOGLE, SubscriptionSource.fromWireValue("google"))
        assertEquals(SubscriptionSource.GOOGLE_LIFETIME, SubscriptionSource.fromWireValue("google_lifetime"))
        assertEquals(SubscriptionSource.ELSEWHERE, SubscriptionSource.fromWireValue("amazon"))
    }
}
