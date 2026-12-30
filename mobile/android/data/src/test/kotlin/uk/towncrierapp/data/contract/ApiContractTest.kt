package uk.towncrierapp.data.contract

import kotlinx.coroutines.test.runTest
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonNull
import okhttp3.Request
import okio.Buffer
import org.junit.jupiter.api.DynamicTest
import org.junit.jupiter.api.Test
import org.junit.jupiter.api.TestFactory
import uk.towncrierapp.data.api.AnonymousApiClient
import uk.towncrierapp.data.api.ApiClient
import uk.towncrierapp.data.api.FakeHttpTransport
import uk.towncrierapp.domain.auth.FakeAuthenticationService
import kotlin.test.assertEquals
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue

/** Holds Android to the API contract goldens shared with the Go and iOS tests. */
class ApiContractTest {
    private val cases =
        profileContractCases + watchZoneContractCases + applicationContractCases + webhookContractCases +
            anonymousContractCases + deviceTokenContractCases + subscriptionContractCases

    @Test
    fun `every android contract in routes json has a case and no case is stale`() {
        val listed = ContractFiles.androidContracts().keys

        assertEquals(
            emptySet(),
            listed - cases.keys,
            "routes.json lists these contracts for android but no test covers them",
        )
        assertEquals(
            emptySet(),
            cases.keys - listed,
            "these cases cover contracts that routes.json does not list for android",
        )
    }

    @TestFactory
    fun `repositories honour each contract`(): List<DynamicTest> {
        val routes = ContractFiles.androidContracts()
        return cases.map { (name, case) ->
            DynamicTest.dynamicTest(name) { verify(name, case, assertNotNull(routes[name], "unlisted: $name")) }
        }
    }

    private fun verify(
        name: String,
        case: ContractCase,
        route: ContractRoute,
    ) = runTest {
        val requestGolden = ContractFiles.request(name)
        val responseGolden = ContractFiles.response(name)
        assertTrue(requestGolden != null || responseGolden != null, "no golden for $name")
        val transport = FakeHttpTransport()
        transport.enqueueResponse(200, responseGolden.orEmpty())

        val anonymous = case.exerciseAnonymous
        if (anonymous != null) {
            anonymous(AnonymousApiClient("https://api-dev.towncrierapp.uk", transport))
        } else {
            case.exercise(ApiClient("https://api-dev.towncrierapp.uk", transport, FakeAuthenticationService()))
        }

        val request = transport.requests.single()
        assertEquals(route.method, request.method)
        assertEquals(case.path, request.url.encodedPath)
        assertTrue(route.matches(request.url.encodedPath), "${request.url.encodedPath} does not match ${route.path}")
        assertBody(requestGolden, request)
        if (anonymous != null) assertNull(request.header("Authorization"))
        if (responseGolden != null) {
            assertEquals(
                case.ignoredKeys,
                unreadKeys(Json.parseToJsonElement(responseGolden), case.responseDescriptor),
                "the response golden keys Android does not read differ from the ignore list",
            )
        }
    }

    private fun assertBody(
        golden: String?,
        request: Request,
    ) {
        val sent = Buffer().also { request.body?.writeTo(it) }.readUtf8()
        val expected = golden?.let(Json::parseToJsonElement)
        if (expected == null || expected == JsonNull) {
            assertEquals("", sent, "expected no request body")
            assertNull(request.header("Content-Type"))
        } else {
            assertTrue(sent.isNotEmpty(), "expected a request body: $expected")
            assertTrue(
                jsonEquals(expected, Json.parseToJsonElement(sent)),
                "request body differs\nexpected: $expected\nactual:   $sent",
            )
        }
    }
}
