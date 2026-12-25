package uk.towncrierapp.data.api

import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.serialization.KSerializer
import uk.towncrierapp.domain.auth.DomainError
import java.io.IOException
import java.io.InterruptedIOException

private const val RETRY_DELAY_MILLIS = 500L
private val TRANSIENT_STATUSES = setOf(503, 504)

/**
 * The client for endpoints that need no session. It holds no [uk.towncrierapp.domain.auth.AuthenticationService],
 * sends no `Authorization` header, and never reports a session expiry: a 401 is a [DomainError.ServerError] like
 * any other unrecognised status. It retries nothing unless a call asks for it. Other failures map as [ApiClient]
 * maps them.
 */
public class AnonymousApiClient(
    private val baseUrl: String,
    private val transport: HttpTransport,
    private val enableDebugLogging: Boolean = false,
    private val io: CoroutineDispatcher = Dispatchers.IO,
) {
    internal suspend fun <T> request(
        endpoint: ApiEndpoint,
        serializer: KSerializer<T>,
        retriesOnce: Boolean = false,
    ): T = exchange(endpoint, retriesOnce) { decode(it, serializer) }

    /**
     * Returns the body of a successful response, which may be empty. [retriesOnce] sends once more, half a second
     * later, after a 503, a 504 or a timeout.
     */
    internal suspend fun send(
        endpoint: ApiEndpoint,
        retriesOnce: Boolean = false,
    ): String = exchange(endpoint, retriesOnce) { it }

    /** [read] runs on [io], straight after the body arrives. */
    @Suppress("SwallowedException") // Offline is one case to callers, whatever the socket said.
    private suspend fun <T> exchange(
        endpoint: ApiEndpoint,
        retriesOnce: Boolean,
        read: (String) -> T,
    ): T =
        try {
            if (retriesOnce) attemptTwice(endpoint, read) else attempt(endpoint, read)
        } catch (e: IOException) {
            throw DomainError.NetworkUnavailable
        }

    @Suppress("SwallowedException") // A timeout is retried, and the second attempt reports for itself.
    private suspend fun <T> attemptTwice(
        endpoint: ApiEndpoint,
        read: (String) -> T,
    ): T {
        try {
            return attempt(endpoint, read)
        } catch (e: InterruptedIOException) {
            delay(RETRY_DELAY_MILLIS)
        } catch (e: DomainError.ServerError) {
            if (e.status !in TRANSIENT_STATUSES) throw e
            delay(RETRY_DELAY_MILLIS)
        }
        return attempt(endpoint, read)
    }

    private suspend fun <T> attempt(
        endpoint: ApiEndpoint,
        read: (String) -> T,
    ): T =
        transport.exchange(
            requestBuilder(baseUrl, endpoint).build(),
            io,
            enableDebugLogging,
            ::logToLogcat,
        ) { response ->
            val bodyText = response.bodyText()
            if (response.code >= 400) throw apiError(response.code, bodyText)
            read(bodyText)
        }
}
