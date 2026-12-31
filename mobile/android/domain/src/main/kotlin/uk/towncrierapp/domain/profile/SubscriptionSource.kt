package uk.towncrierapp.domain.profile

/** Who is charging for, or granted, the paid plan: the `subscriptionSource` of `GET /v1/me`. */
public enum class SubscriptionSource(
    public val wireValue: String,
) {
    APPLE("apple"),
    APPLE_LIFETIME("apple_lifetime"),
    GOOGLE("google"),
    GOOGLE_LIFETIME("google_lifetime"),
    STRIPE("stripe"),
    STRIPE_LIFETIME("stripe_lifetime"),
    OFFER_CODE("offer_code"),
    ADMIN("admin"),

    /** A source this build does not know. */
    ELSEWHERE("elsewhere"),
    ;

    public val isLifetime: Boolean get() = this == APPLE_LIFETIME || this == GOOGLE_LIFETIME || this == STRIPE_LIFETIME

    public companion object {
        /** An unrecognised value is [ELSEWHERE], so the user is not sold a second plan. */
        public fun fromWireValue(value: String): SubscriptionSource =
            entries.firstOrNull { it.wireValue == value } ?: ELSEWHERE
    }
}
