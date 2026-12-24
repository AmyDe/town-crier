package uk.towncrierapp.data.api

import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.Dispatchers
import kotlinx.serialization.KSerializer
import uk.towncrierapp.domain.auth.DomainError
import java.io.IOException

/**
 * The client for endpoints that need no session. It holds no [uk.towncrierapp.domain.auth.AuthenticationService],
 * sends no `Authorization` header, never retries, and never reports a session expiry: a 401 is a
 * [DomainError.ServerError] like any other unrecognised status. Other failures map as [ApiClient] maps them.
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
    ): T = decode(send(endpoint), serializer)

    /** Returns the body of a successful response, which may be empty. */
    @Suppress("SwallowedException")
    internal suspend fun send(endpoint: ApiEndpoint): String =
        try {
            transport.exchange(
                requestBuilder(baseUrl, endpoint).build(),
                io,
                enableDebugLogging,
                ::logToLogcat,
            ) { response ->
                val bodyText = response.bodyText()
                if (response.code >= 400) throw apiError(response.code, bodyText)
                bodyText
            }
        } catch (e: IOException) {
            throw DomainError.NetworkUnavailable
        }
}
