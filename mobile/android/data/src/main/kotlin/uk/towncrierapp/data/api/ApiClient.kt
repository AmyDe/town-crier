package uk.towncrierapp.data.api

import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlinx.serialization.KSerializer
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
 * The client for endpoints that act for the signed-in user. Every request:
 * requires a session first (else [DomainError.SessionExpired], no network
 * call); attaches `Authorization: Bearer`, `Accept: application/json`
 * always, `Content-Type: application/json` only with a body; on 401,
 * refreshes the session once and retries once; other failures map by status and
 * error code to a [DomainError] and are not retried. A request that ends in
 * [DomainError.SessionExpired] is reported to [sessionExpiry]. Responses are read,
 * decoded and closed on [io]; results and [sessionExpiry] resume in the caller's context.
 */
public class ApiClient(
    private val baseUrl: String,
    private val transport: HttpTransport,
    private val authService: AuthenticationService,
    private val enableDebugLogging: Boolean = false,
    private val sessionExpiry: SessionExpiryReporter = SessionExpiryReporter.None,
    private val io: CoroutineDispatcher = Dispatchers.IO,
) {
    // Replaceable so that a JVM test, which has no android.util.Log, can read the debug log.
    internal var logLine: (String) -> Unit = ::logToLogcat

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
        log(enableDebugLogging, logLine) { "▶ requesting session" }
        return authService.currentSession() ?: run {
            log(enableDebugLogging, logLine) { "✗ no active session" }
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
        exchange(endpoint, accessToken) { response ->
            val bodyText = response.bodyText()
            throwIfFailed(response.code, bodyText)
            PagedResult(decode(bodyText, serializer), response.header("X-Next-Cursor"))
        }

    private suspend fun executeBytes(
        endpoint: ApiEndpoint,
        accessToken: String,
    ): ByteArray =
        exchange(endpoint, accessToken) { response ->
            val bytes = response.body?.bytes() ?: ByteArray(0)
            throwIfFailed(response.code, String(bytes, Charsets.UTF_8))
            bytes
        }

    private suspend fun <T> exchange(
        endpoint: ApiEndpoint,
        accessToken: String,
        read: (Response) -> T,
    ): T {
        val request = requestBuilder(baseUrl, endpoint).header("Authorization", "Bearer $accessToken").build()
        return transport.exchange(request, io, enableDebugLogging, logLine, read)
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

private fun throwIfFailed(
    status: Int,
    body: String,
) {
    when {
        status == 401 -> throw UnauthorizedException()
        status >= 400 -> throw apiError(status, body)
    }
}
