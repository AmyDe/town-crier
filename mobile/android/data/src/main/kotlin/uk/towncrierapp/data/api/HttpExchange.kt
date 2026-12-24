package uk.towncrierapp.data.api

import android.util.Log
import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.withContext
import kotlinx.serialization.KSerializer
import kotlinx.serialization.json.Json
import okhttp3.HttpUrl.Companion.toHttpUrl
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.Request
import okhttp3.RequestBody
import okhttp3.RequestBody.Companion.toRequestBody
import okhttp3.Response
import uk.towncrierapp.domain.auth.DomainError

private val json = Json { ignoreUnknownKeys = true }

// No charset parameter: BridgeInterceptor rewrites the Content-Type header
// from this RequestBody's media type, so this value, not the explicit
// header() call below, is what reaches the wire.
private val jsonMediaType = "application/json".toMediaType()
private val emptyBody: RequestBody = ByteArray(0).toRequestBody(null)

/** The request for [endpoint] under [baseUrl], without any credentials. */
internal fun requestBuilder(
    baseUrl: String,
    endpoint: ApiEndpoint,
): Request.Builder {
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
    return builder
}

/**
 * Sends [request] and hands the response to [read]. The response never leaves [io]: closing one with an unread
 * body does network I/O, which Android forbids on the main thread, and a cancellation would otherwise skip
 * straight to that close.
 */
internal suspend fun <T> HttpTransport.exchange(
    request: Request,
    io: CoroutineDispatcher,
    enableDebugLogging: Boolean,
    logLine: (String) -> Unit,
    read: (Response) -> T,
): T =
    withContext(io) {
        val line = "${request.method} ${request.url.encodedPath}"
        log(enableDebugLogging, logLine) { "→ $line" }
        execute(request).use { response ->
            log(enableDebugLogging, logLine) { "← $line ${response.code}" }
            read(response)
        }
    }

internal fun Response.bodyText(): String = body?.string().orEmpty()

internal fun <T> decode(
    body: String,
    serializer: KSerializer<T>,
): T =
    try {
        json.decodeFromString(serializer, body)
    } catch (e: IllegalArgumentException) {
        throw DomainError.Unexpected("Failed to decode response: ${e.message}", cause = e)
    }

internal inline fun log(
    enableDebugLogging: Boolean,
    logLine: (String) -> Unit,
    message: () -> String,
) {
    if (enableDebugLogging) logLine(message())
}

// Never called by plain JVM unit tests, which have no android.util.Log.
internal fun logToLogcat(line: String) {
    Log.d("ApiClient", line)
}
