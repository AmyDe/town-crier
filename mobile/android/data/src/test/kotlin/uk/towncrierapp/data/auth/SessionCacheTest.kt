package uk.towncrierapp.data.auth

import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.async
import kotlinx.coroutines.test.advanceUntilIdle
import kotlinx.coroutines.test.runTest
import org.junit.jupiter.api.Test
import uk.towncrierapp.domain.auth.AuthSession
import uk.towncrierapp.domain.auth.anAuthSession
import java.time.Clock
import java.time.Instant
import java.time.ZoneOffset
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertNull

/**
 * In-memory session cache: a hit while the access token has
 * >= [SessionCache]'s lead time to expiry avoids a `SecureCredentialsManager`
 * read on every call, and concurrent cold reads single-flight to one loader
 * invocation rather than each hitting the credentials store.
 */
class SessionCacheTest {
    private val expiresAt = Instant.parse("2026-07-20T15:00:00Z")

    private fun clockAt(instant: Instant): Clock = Clock.fixed(instant, ZoneOffset.UTC)

    @Test
    fun `current is null when nothing has been cached yet`() =
        runTest {
            val cache = SessionCache(scope = backgroundScope)

            assertNull(cache.current(clockAt(expiresAt.minusSeconds(120))))
        }

    @Test
    fun `current returns the cached session while the access token has at least the lead time left`() =
        runTest {
            val cache = SessionCache(scope = backgroundScope, leadTimeSeconds = 60)
            val session = anAuthSession(expiresAt = expiresAt)
            cache.store(session)

            val result = cache.current(clockAt(expiresAt.minusSeconds(61)))

            assertEquals(session, result)
        }

    @Test
    fun `current is null once the access token is within the lead time of expiry`() =
        runTest {
            val cache = SessionCache(scope = backgroundScope, leadTimeSeconds = 60)
            cache.store(anAuthSession(expiresAt = expiresAt))

            assertNull(cache.current(clockAt(expiresAt.minusSeconds(59))))
            assertNull(cache.current(clockAt(expiresAt)))
        }

    @Test
    fun `currentOrLoad returns the cached session without invoking the loader when the cache is valid`() =
        runTest {
            val cache = SessionCache(scope = backgroundScope, leadTimeSeconds = 60)
            val session = anAuthSession(expiresAt = expiresAt)
            cache.store(session)
            var loaderCalls = 0

            val result =
                cache.currentOrLoad(clockAt(expiresAt.minusSeconds(120))) {
                    loaderCalls++
                    anAuthSession()
                }

            assertEquals(session, result)
            assertEquals(0, loaderCalls)
        }

    @Test
    fun `currentOrLoad invokes the loader and caches the result on a cold cache`() =
        runTest {
            val cache = SessionCache(scope = backgroundScope)
            val loaded = anAuthSession(accessToken = "freshly-loaded")

            val result = cache.currentOrLoad(clockAt(expiresAt.minusSeconds(120))) { loaded }

            assertEquals(loaded, result)
            assertEquals(loaded, cache.current(clockAt(expiresAt.minusSeconds(120))))
        }

    @Test
    fun `concurrent cold callers single-flight to exactly one loader invocation`() =
        runTest {
            // Scoped to the test coroutine itself (not backgroundScope) so
            // advanceUntilIdle() deterministically drives both the outer
            // callers and SessionCache's internal loader coroutine.
            val cache = SessionCache(scope = this)
            var loaderCalls = 0
            val gate = CompletableDeferred<Unit>()
            val loader: suspend () -> AuthSession? = {
                loaderCalls++
                gate.await()
                anAuthSession()
            }
            val clock = clockAt(expiresAt.minusSeconds(120))

            val first = async { cache.currentOrLoad(clock, loader) }
            val second = async { cache.currentOrLoad(clock, loader) }
            advanceUntilIdle()
            assertEquals(1, loaderCalls)

            gate.complete(Unit)
            assertEquals(first.await(), second.await())
        }

    @Test
    fun `a failed load is not kept and the next call runs the loader again`() =
        runTest {
            val cache = SessionCache(scope = CoroutineScope(coroutineContext + SupervisorJob()))
            val clock = clockAt(expiresAt.minusSeconds(120))
            val loaded = anAuthSession(accessToken = "second-try")

            assertFailsWith<IllegalStateException> {
                cache.currentOrLoad(clock) { error("credentials store unavailable") }
            }
            val result = cache.currentOrLoad(clock) { loaded }

            assertEquals(loaded, result)
        }

    @Test
    fun `clear drops the cached session`() =
        runTest {
            val cache = SessionCache(scope = backgroundScope)
            cache.store(anAuthSession(expiresAt = expiresAt))

            cache.clear()

            assertNull(cache.current(clockAt(expiresAt.minusSeconds(120))))
        }

    @Test
    fun `a load that overlaps clear is not cached, and its caller still gets the result`() =
        runTest {
            val cache = SessionCache(scope = this)
            val gate = CompletableDeferred<Unit>()
            val clock = clockAt(expiresAt.minusSeconds(120))
            val loaded = anAuthSession(expiresAt = expiresAt)
            val load =
                async {
                    cache.currentOrLoad(clock) {
                        gate.await()
                        loaded
                    }
                }
            advanceUntilIdle()

            cache.clear()
            gate.complete(Unit)

            assertEquals(loaded, load.await())
            assertNull(cache.current(clock))
        }
}
