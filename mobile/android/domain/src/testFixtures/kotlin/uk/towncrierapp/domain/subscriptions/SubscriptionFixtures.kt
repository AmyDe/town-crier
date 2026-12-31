package uk.towncrierapp.domain.subscriptions

fun aPersonalMonthly(trialDays: Int? = null) =
    SubscriptionProduct(
        PlayProductIds.PERSONAL,
        "monthly",
        SubscriptionTier.PERSONAL,
        SubscriptionPeriod.MONTHLY,
        "£2.99",
        2_990_000,
        "GBP",
        trialDays,
    )

fun aProMonthly(trialDays: Int? = null) =
    SubscriptionProduct(
        PlayProductIds.PRO,
        "monthly",
        SubscriptionTier.PRO,
        SubscriptionPeriod.MONTHLY,
        "£5.99",
        5_990_000,
        "GBP",
        trialDays,
    )

fun aProAnnual(trialDays: Int? = null) =
    SubscriptionProduct(
        PlayProductIds.PRO,
        "annual",
        SubscriptionTier.PRO,
        SubscriptionPeriod.ANNUAL,
        "£49.99",
        49_990_000,
        "GBP",
        trialDays,
    )

fun aLifetime() =
    SubscriptionProduct(
        PlayProductIds.LIFETIME,
        null,
        SubscriptionTier.PRO,
        SubscriptionPeriod.LIFETIME,
        "£69.99",
        69_990_000,
        "GBP",
    )

fun allPlans() = listOf(aPersonalMonthly(), aProMonthly(), aProAnnual(), aLifetime())

fun aPurchase(
    productId: String = PlayProductIds.PRO,
    purchaseToken: String = "play-token",
    accountId: String? = "account-token",
    isPending: Boolean = false,
    isSuspended: Boolean = false,
    isAcknowledged: Boolean = false,
    isAutoRenewing: Boolean = true,
) = StorePurchase(productId, purchaseToken, accountId, isPending, isSuspended, isAcknowledged, isAutoRenewing)
