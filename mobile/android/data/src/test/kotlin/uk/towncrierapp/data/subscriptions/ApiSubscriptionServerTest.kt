package uk.towncrierapp.data.subscriptions

import kotlinx.coroutines.test.runTest
import uk.towncrierapp.data.api.ApiClient
import uk.towncrierapp.data.api.FakeHttpTransport
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.auth.FakeAuthenticationService
import uk.towncrierapp.domain.subscriptions.PurchaseVerdict
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertFalse

class ApiSubscriptionServerTest {
    private val transport = FakeHttpTransport()
    private val server =
        ApiSubscriptionServer(ApiClient("https://api-dev.towncrierapp.uk", transport, FakeAuthenticationService()))

    private suspend fun verify() = server.verify("uk.towncrierapp.pro", "token")

    private fun answer(state: String) = """{"purchases":[{"productId":"p","state":"$state","acknowledged":false}]}"""

    @Test
    fun `each server state maps to a verdict`() =
        runTest {
            val expected =
                mapOf(
                    "active" to PurchaseVerdict.ACTIVE,
                    "pending" to PurchaseVerdict.PENDING,
                    "inactive" to PurchaseVerdict.INACTIVE,
                    "claimed" to PurchaseVerdict.CLAIMED,
                    "something-new" to PurchaseVerdict.INACTIVE,
                )
            for ((state, verdict) in expected) {
                transport.enqueueResponse(200, answer(state))
                assertEquals(verdict, verify(), state)
            }
        }

    @Test
    fun `a purchase owned by another account is claimed`() =
        runTest {
            transport.enqueueResponse(409, """{"error":"transaction_already_claimed","message":"m"}""")

            assertEquals(PurchaseVerdict.CLAIMED, verify())
        }

    @Test
    fun `an invalid purchase grants nothing`() =
        runTest {
            transport.enqueueResponse(400, """{"error":"invalid_purchase","message":"m"}""")

            assertEquals(PurchaseVerdict.INACTIVE, verify())
        }

    @Test
    fun `billing switched off is its own failure`() =
        runTest {
            transport.enqueueResponse(503, """{"error":"billing_unavailable","message":"m"}""")

            assertFailsWith<DomainError.BillingUnavailable> { verify() }
        }

    @Test
    fun `an unreachable store stays a retryable failure`() =
        runTest {
            transport.enqueueResponse(503, """{"error":"store_unavailable","message":"m"}""")

            assertFailsWith<DomainError.ServerError> { verify() }
        }

    @Test
    fun `a status without playAvailable means Play billing is off`() =
        runTest {
            transport.enqueueResponse(200, """{"available":true,"lastCheckoutOutcome":null,"trialAvailable":true}""")

            assertFalse(server.isPlayBillingAvailable())
        }
}
