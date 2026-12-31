package uk.towncrierapp.data.contract

import uk.towncrierapp.data.subscriptions.ApiSubscriptionServer
import uk.towncrierapp.data.subscriptions.BillingStatusDto
import uk.towncrierapp.data.subscriptions.VerifyPlayResponseDto
import uk.towncrierapp.domain.subscriptions.PlayProductIds
import uk.towncrierapp.domain.subscriptions.PurchaseVerdict
import kotlin.test.assertEquals
import kotlin.test.assertTrue

internal val subscriptionContractCases: Map<String, ContractCase> =
    mapOf(
        "play-purchase-verify" to
            ContractCase(
                path = "/v1/subscriptions/verify-play",
                responseDescriptor = VerifyPlayResponseDto.serializer().descriptor,
                ignoredKeys =
                    setOf(
                        "tier",
                        "subscriptionExpiry",
                        "entitlements",
                        "watchZoneLimit",
                        "inTrial",
                        "subscriptionSource",
                        "purchases[].productId",
                        "purchases[].acknowledged",
                    ),
            ) { client ->
                assertEquals(
                    PurchaseVerdict.ACTIVE,
                    ApiSubscriptionServer(client).verify(PlayProductIds.PRO, "contract-purchase-token"),
                )
            },
        "billing-status-play" to
            ContractCase(
                path = "/v1/billing/status",
                responseDescriptor = BillingStatusDto.serializer().descriptor,
                ignoredKeys = setOf("available", "lastCheckoutOutcome", "trialAvailable"),
            ) { client ->
                assertTrue(ApiSubscriptionServer(client).isPlayBillingAvailable())
            },
    )
