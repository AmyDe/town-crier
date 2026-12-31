package uk.towncrierapp.data.subscriptions

import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json
import uk.towncrierapp.data.api.ApiClient
import uk.towncrierapp.data.api.ApiEndpoint
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.subscriptions.PurchaseVerdict
import uk.towncrierapp.domain.subscriptions.SubscriptionServer

private const val VERIFY_PATH = "/v1/subscriptions/verify-play"
private const val BAD_REQUEST = 400

/** [SubscriptionServer] over `POST /v1/subscriptions/verify-play` and `GET /v1/billing/status`. */
public class ApiSubscriptionServer(
    private val apiClient: ApiClient,
) : SubscriptionServer {
    @Suppress("SwallowedException")
    // A refused purchase is an answer about the purchase, not a failed request.
    override suspend fun verify(
        productId: String,
        purchaseToken: String,
    ): PurchaseVerdict {
        val request = VerifyPlayRequestDto(listOf(PlayPurchaseDto(productId, purchaseToken)))
        val body = Json.encodeToString(VerifyPlayRequestDto.serializer(), request)
        return try {
            apiClient
                .request(ApiEndpoint.post(VERIFY_PATH, body), VerifyPlayResponseDto.serializer())
                .purchases
                .firstOrNull()
                .verdict()
        } catch (e: DomainError.TransactionAlreadyClaimed) {
            PurchaseVerdict.CLAIMED
        } catch (e: DomainError.ServerError) {
            if (e.status != BAD_REQUEST) throw e
            PurchaseVerdict.INACTIVE
        }
    }

    override suspend fun isPlayBillingAvailable(): Boolean =
        apiClient.request(ApiEndpoint.get("/v1/billing/status"), BillingStatusDto.serializer()).playAvailable

    private fun VerifiedPurchaseDto?.verdict(): PurchaseVerdict =
        when (this?.state) {
            "active" -> PurchaseVerdict.ACTIVE
            "pending" -> PurchaseVerdict.PENDING
            "claimed" -> PurchaseVerdict.CLAIMED
            else -> PurchaseVerdict.INACTIVE
        }
}

@Serializable
private data class VerifyPlayRequestDto(
    val purchases: List<PlayPurchaseDto>,
)

@Serializable
private data class PlayPurchaseDto(
    val productId: String,
    val purchaseToken: String,
)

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
