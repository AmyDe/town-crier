package uk.towncrierapp.presentation.subscriptions

import uk.towncrierapp.domain.profile.SubscriptionSource

/** Says where a plan bought elsewhere is paid for. It never links anywhere. */
public enum class PaymentNotice {
    WEBSITE,
    APP_STORE,
    ELSEWHERE,
}

/** [playHoldsSubscription] tells a Google Play plan this device can manage from one on another Google account. */
public fun paymentNotice(
    source: SubscriptionSource?,
    playHoldsSubscription: Boolean,
): PaymentNotice? =
    when (source) {
        SubscriptionSource.STRIPE, SubscriptionSource.STRIPE_LIFETIME -> PaymentNotice.WEBSITE

        // A one-off Apple purchase has nothing to change or cancel.
        SubscriptionSource.APPLE -> PaymentNotice.APP_STORE

        SubscriptionSource.ELSEWHERE -> PaymentNotice.ELSEWHERE

        SubscriptionSource.GOOGLE -> PaymentNotice.ELSEWHERE.takeUnless { playHoldsSubscription }

        SubscriptionSource.APPLE_LIFETIME,
        SubscriptionSource.GOOGLE_LIFETIME,
        SubscriptionSource.OFFER_CODE,
        SubscriptionSource.ADMIN,
        null,
        -> null
    }
