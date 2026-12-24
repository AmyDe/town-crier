package uk.towncrierapp.data.api

import android.util.Log
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlinx.serialization.KSerializer
import kotlinx.serialization.json.Json
import okhttp3.HttpUrl.Companion.toHttpUrl
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.Request
import okhttp3.RequestBody
import okhttp3.RequestBody.Companion.toRequestBody
import okhttp3.Response
import uk.towncrierapp.domain.auth.AuthSession
import uk.towncrierapp.domain.auth.AuthenticationService
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.auth.SessionExpiryReporter
import java.io.IOException

/** `requestPaged`'s result: the decoded body plus the opaque `X-Next-Cursor` continuation token (`null` on the last page). */
internal data class PagedResult<T>(
    val value: T,
    val nextCursor: String?,
)

private class UnauthorizedException : Exception()

/**
 * Hand-rolled API client (no Retrofit). Every request:
 * requires a session first (else [DomainError.SessionExpired], no network
 * call); attaches `Authorization: Bearer`, `Accept: application/json`
 * always, `Content-Type: application/json` only with a body; on 401,
 * refreshes the session once and retries once; 403 is sniffed for an
 * `insufficient_entitlement` body; 404 and other >=400 map to their
 * `DomainError` cases; nothing else retries. A request that ends in
 * [DomainError.SessionExpired] is reported to [sessionExpiry]. Bodies are read
 * and decoded on [io]; results and [sessionExpiry] resume in the caller's context.
 */
public class ApiClient(
    private val baseUrl: String,
    private val transport: HttpTransport,
    private val authService: AuthenticationService,
    private val enableDebugLogging: Boolean = false,
    private val sessionExpiry: SessionExpiryReporter = SessionExpiryReporter.None,
    private val io: CoroutineDispatcher = Dispatchers.IO,
) {
    internal suspend fun <T> request(
        endpoint: ApiEndpoint,
        serializer: KSerializer<T>,
    ): T = performRequest(endpoint, serializer).value

    internal suspend fun <T> requestPaged(
        endpoint: ApiEndpoint,
        serializer: KSerializer<T>,
    ): PagedResult<T> = performRequest(endpoint, serializer)

    /** Returns the raw response body bytes untouched, for opaque payloads. */
    internal suspend fun requestBytes(endpoint: ApiEndpoint): ByteArray =
        sessionExpiry.reporting {
            val session = requireSession()
            withRetryOn401(session.accessToken) { accessToken -> executeBytes(endpoint, accessToken) }
        }

    private suspend fun <T> performRequest(
        endpoint: ApiEndpoint,
        serializer: KSerializer<T>,
    ): PagedResult<T> =
        sessionExpiry.reporting {
            val session = requireSession()
            withRetryOn401(session.accessToken) { accessToken -> executeAndDecode(endpoint, accessToken, serializer) }
        }

    @Suppress("SwallowedException", "TooGenericExceptionCaught")
    private suspend fun <T> withRetryOn401(
        initialAccessToken: String,
        action: suspend (accessToken: String) -> T,
    ): T =
        try {
            action(initialAccessToken)
        } catch (e: CancellationException) {
            throw e
        } catch (e: UnauthorizedException) {
            val refreshed = refreshOrThrow()
            try {
                action(refreshed.accessToken)
            } catch (e2: CancellationException) {
                throw e2
            } catch (e2: IOException) {
                throw DomainError.NetworkUnavailable
            } catch (e2: UnauthorizedException) {
                throw DomainError.SessionExpired
            }
        } catch (e: IOException) {
            throw DomainError.NetworkUnavailable
        }

    private suspend fun requireSession(): AuthSession {
        log(enableDebugLogging) { "▶ requesting session" }
        return authService.currentSession() ?: run {
            log(enableDebugLogging) { "✗ no active session" }
            throw DomainError.SessionExpired
        }
    }

    // An unrecognised failure must not sign the user out, so it is never mapped to SessionExpired.
    @Suppress("SwallowedException", "TooGenericExceptionCaught", "ThrowsCount")
    private suspend fun refreshOrThrow(): AuthSession =
        try {
            authService.refreshSession()
        } catch (e: CancellationException) {
            throw e
        } catch (e: DomainError) {
            throw e
        } catch (e: IOException) {
            throw DomainError.NetworkUnavailable
        } catch (e: Exception) {
            throw DomainError.Unexpected("Could not refresh the session", cause = e)
        }

    private suspend fun <T> executeAndDecode(
        endpoint: ApiEndpoint,
        accessToken: String,
        serializer: KSerializer<T>,
    ): PagedResult<T> =
        executeRaw(endpoint, accessToken).use { response ->
            withContext(io) {
                val bodyText = response.body?.string().orEmpty()
                mapHttpStatus(response.code, bodyText)
                PagedResult(decode(bodyText, serializer), response.header("X-Next-Cursor"))
            }
        }

    private suspend fun executeBytes(
        endpoint: ApiEndpoint,
        accessToken: String,
    ): ByteArray =
        executeRaw(endpoint, accessToken).use { response ->
            withContext(io) {
                val bytes = response.body?.bytes() ?: ByteArray(0)
                mapHttpStatus(response.code, String(bytes, Charsets.UTF_8))
                bytes
            }
        }

    private suspend fun executeRaw(
        endpoint: ApiEndpoint,
        accessToken: String,
    ): Response {
        val request = buildRequest(baseUrl, endpoint, accessToken)
        log(enableDebugLogging) { "→ ${endpoint.method} ${endpoint.path}" }
        val response = transport.execute(request)
        log(enableDebugLogging) { "← ${endpoint.method} ${endpoint.path} ${response.code}" }
        return response
    }
}

private suspend fun <T> SessionExpiryReporter.reporting(block: suspend () -> T): T {
    // Read before the request, so a late failure can only end the session it was made in.
    val sessionToken = currentSessionToken()
    return try {
        block()
    } catch (e: DomainError.SessionExpired) {
        sessionExpired(sessionToken)
        throw e
    }
}

private val json = Json { ignoreUnknownKeys = true }

private inline fun log(
    enableDebugLogging: Boolean,
    message: () -> String,
) {
    // Guarded so plain JVM unit tests (enableDebugLogging = false by default)
    // never touch android.util.Log.
    if (enableDebugLogging) Log.d("ApiClient", message())
}

// No charset parameter: BridgeInterceptor rewrites the Content-Type header
// from this RequestBody's media type, so this value, not the explicit
// header() call below, is what reaches the wire.
private val jsonMediaType = "application/json".toMediaType()
private val emptyBody: RequestBody = ByteArray(0).toRequestBody(null)

private fun buildRequest(
    baseUrl: String,
    endpoint: ApiEndpoint,
    accessToken: String,
): Request {
    val urlBuilder = baseUrl.toHttpUrl().newBuilder()
    endpoint.path
        .trim('/')
        .split("/")
        .filter { it.isNotEmpty() }
        // addEncodedPathSegment, not addPathSegment, so a pre-encoded "%2F"
        // within one segment (e.g. ApiSavedApplicationRepository's id) is not
        // double-encoded to "%252F"; other unsafe characters are still encoded.
        .forEach { urlBuilder.addEncodedPathSegment(it) }
    endpoint.query.forEach { (name, value) -> urlBuilder.addQueryParameter(name, value) }

    val builder =
        Request
            .Builder()
            .url(urlBuilder.build())
            .header("Authorization", "Bearer $accessToken")
            .header("Accept", "application/json")

    val requestBody = endpoint.body?.toRequestBody(jsonMediaType)
    if (requestBody != null) {
        builder.header("Content-Type", "application/json")
    }
    when (endpoint.method) {
        "GET" -> builder.get()
        "DELETE" -> if (requestBody != null) builder.delete(requestBody) else builder.delete()
        "POST" -> builder.post(requestBody ?: emptyBody)
        "PUT" -> builder.put(requestBody ?: emptyBody)
        "PATCH" -> builder.patch(requestBody ?: emptyBody)
        else -> error("Unsupported HTTP method: ${endpoint.method}")
    }
    return builder.build()
}

// One branch per HTTP status bucket (401/403/404/other) is the contract, not a
// complexity smell to fix by merging branches.
@Suppress("ThrowsCount")
private fun mapHttpStatus(
    code: Int,
    body: String,
) {
    when {
        code in 200..299 -> return
        code == 401 -> throw UnauthorizedException()
        code == 403 -> throw mapForbidden(body)
        code == 404 -> throw DomainError.NotFound
        code >= 400 -> throw DomainError.ServerError(code, body.ifBlank { null })
    }
}

private fun mapForbidden(body: String): DomainError {
    val required = insufficientEntitlementRequired(body)
    return if (required != null) {
        DomainError.InsufficientEntitlement(required)
    } else {
        DomainError.ServerError(403, body.ifBlank { null })
    }
}

@Suppress("SwallowedException")
// Most 403s aren't the entitlement envelope, so a parse failure is routine.
private fun insufficientEntitlementRequired(body: String): String? =
    try {
        val decoded = json.decodeFromString(InsufficientEntitlementBody.serializer(), body)
        decoded.required.takeIf { decoded.error == "insufficient_entitlement" }
    } catch (e: IllegalArgumentException) {
        // SerializationException extends IllegalArgumentException.
        null
    }

private fun <T> decode(
    body: String,
    serializer: KSerializer<T>,
): T =
    try {
        json.decodeFromString(serializer, body)
    } catch (e: IllegalArgumentException) {
        throw DomainError.Unexpected("Failed to decode response: ${e.message}", cause = e)
    }

@kotlinx.serialization.Serializable
private data class InsufficientEntitlementBody(
    val error: String,
    val required: String,
)
