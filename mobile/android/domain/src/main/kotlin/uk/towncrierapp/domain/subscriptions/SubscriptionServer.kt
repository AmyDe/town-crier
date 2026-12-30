package uk.towncrierapp.domain.subscriptions

/** The server's answer about one purchase. */
public enum class PurchaseVerdict {
    ACTIVE,
    PENDING,

    /** Grants nothing: ended, on hold or not a real purchase. */
    INACTIVE,

    /** Already linked to a different account. */
    CLAIMED,
}

/** Town Crier's own record of Play billing. */
public interface SubscriptionServer {
    /**
     * Records one purchase for the signed-in account; the server then acknowledges it.
     * @throws uk.towncrierapp.domain.auth.DomainError `BillingUnavailable`, or a retryable failure.
     */
    public suspend fun verify(
        productId: String,
        purchaseToken: String,
    ): PurchaseVerdict

    /**
     * Whether the server can record new Play purchases now.
     * @throws uk.towncrierapp.domain.auth.DomainError on a failed request.
     */
    public suspend fun isPlayBillingAvailable(): Boolean
}
