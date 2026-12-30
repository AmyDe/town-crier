package uk.towncrierapp.data.subscriptions

import kotlinx.serialization.Serializable
import uk.towncrierapp.data.api.ApiClient
import uk.towncrierapp.domain.subscriptions.PurchaseVerdict
import uk.towncrierapp.domain.subscriptions.SubscriptionServer

/** [SubscriptionServer] over `POST /v1/subscriptions/verify-play` and `GET /v1/billing/status`. */
public class ApiSubscriptionServer(
    private val apiClient: ApiClient,
) : SubscriptionServer {
    override suspend fun verify(
        productId: String,
        purchaseToken: String,
    ): PurchaseVerdict = TODO()

    override suspend fun isPlayBillingAvailable(): Boolean = TODO()
}

@Serializable
internal data class VerifyPlayResponseDto(
    val purchases: List<VerifiedPurchaseDto>,
)

@Serializable
internal data class VerifiedPurchaseDto(
    val state: String,
)

@Serializable
internal data class BillingStatusDto(
    val playAvailable: Boolean = false,
)
