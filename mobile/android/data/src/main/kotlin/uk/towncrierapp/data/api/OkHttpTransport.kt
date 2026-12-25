package uk.towncrierapp.data.api

import kotlinx.coroutines.suspendCancellableCoroutine
import okhttp3.Call
import okhttp3.Callback
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.Response
import java.io.IOException
import java.util.concurrent.TimeUnit
import kotlin.coroutines.resume
import kotlin.coroutines.resumeWithException

/** The API's HTTP client. It must be told about default network changes. */
public fun townCrierCallFactory(): NetworkAwareCallFactory = NetworkAwareCallFactory(townCrierClient())

internal fun townCrierClient(): OkHttpClient =
    OkHttpClient
        .Builder()
        .readTimeout(READ_TIMEOUT_SECONDS, TimeUnit.SECONDS)
        .build()

/** Sends each request through [callFactory] with [userAgent] as its `User-Agent`. */
public class OkHttpTransport(
    private val callFactory: Call.Factory,
    private val userAgent: String,
) : HttpTransport {
    override suspend fun execute(request: Request): Response =
        callFactory
            .newCall(
                request
                    .newBuilder()
                    .header("User-Agent", userAgent)
                    .build(),
            ).await()
}

private const val READ_TIMEOUT_SECONDS = 30L

@Suppress("RedundantSuspendModifier")
// detekt does not recognise suspendCancellableCoroutine as a suspending call.
private suspend fun Call.await(): Response =
    suspendCancellableCoroutine { continuation ->
        enqueue(
            object : Callback {
                override fun onResponse(
                    call: Call,
                    response: Response,
                ) {
                    continuation.resume(response) { _, value, _ -> value.close() }
                }

                override fun onFailure(
                    call: Call,
                    e: IOException,
                ) {
                    continuation.resumeWithException(e)
                }
            },
        )
        continuation.invokeOnCancellation { cancel() }
    }
