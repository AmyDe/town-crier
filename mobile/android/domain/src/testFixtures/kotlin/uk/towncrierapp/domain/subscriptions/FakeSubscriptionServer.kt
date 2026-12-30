package uk.towncrierapp.domain.subscriptions

import uk.towncrierapp.domain.auth.DomainError

class FakeSubscriptionServer : SubscriptionServer {
    /** Verdict per purchase token; [PurchaseVerdict.ACTIVE] when absent. */
    val verdicts = mutableMapOf<String, PurchaseVerdict>()
    val verifyCalls = mutableListOf<Pair<String, String>>()
    var verifyFailure: DomainError? = null
    var playBillingAvailable = true
    var availabilityFailure: DomainError? = null

    override suspend fun verify(
        productId: String,
        purchaseToken: String,
    ): PurchaseVerdict {
        verifyCalls += productId to purchaseToken
        verifyFailure?.let { throw it }
        return verdicts[purchaseToken] ?: PurchaseVerdict.ACTIVE
    }

    override suspend fun isPlayBillingAvailable(): Boolean {
        availabilityFailure?.let { throw it }
        return playBillingAvailable
    }
}
