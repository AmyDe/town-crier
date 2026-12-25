package uk.towncrierapp.domain.profile

/** Who is charging for, or granted, the paid plan: the `subscriptionSource` of `GET /v1/me`. */
public enum class SubscriptionSource(
    public val wireValue: String,
) {
    APPLE("apple"),
    APPLE_LIFETIME("apple_lifetime"),
    STRIPE("stripe"),
    STRIPE_LIFETIME("stripe_lifetime"),
    OFFER_CODE("offer_code"),
    ADMIN("admin"),
    ;

    public val isLifetime: Boolean get() = this == APPLE_LIFETIME || this == STRIPE_LIFETIME

    public companion object {
        /** Returns `null` for anything unrecognised. */
        public fun fromWireValue(value: String): SubscriptionSource? = entries.firstOrNull { it.wireValue == value }
    }
}
