package uk.towncrierapp.data.auth

import androidx.lifecycle.LifecycleOwner
import com.auth0.android.authentication.AuthenticationException
import com.auth0.android.callback.Callback
import com.auth0.android.provider.WebAuthProvider
import com.auth0.android.result.Credentials
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.job

/**
 * Carries the result of a browser sign-in to the call that opened the browser or, when that call's Activity was
 * destroyed or its process died in the meantime, to whoever asks next. Main thread only.
 */
public class Auth0SignInRelay : Callback<Credentials, AuthenticationException> {
    private var waiting: CompletableDeferred<Result<Credentials>>? = null
    private val unclaimed = Channel<Result<Credentials>>(Channel.CONFLATED)

    /** Call from the Activity's `onCreate`, so that the SDK can deliver to it after a restore. */
    public fun register(owner: LifecycleOwner) {
        WebAuthProvider.registerCallbacks(
            owner,
            // A new object for each owner: the SDK keeps a set and removes the entry when the owner is destroyed.
            loginCallback = object : Callback<Credentials, AuthenticationException> by this {},
            logoutCallback = IgnoredLogout,
        )
    }

    override fun onSuccess(result: Credentials): Unit = deliver(Result.success(result))

    override fun onFailure(error: AuthenticationException): Unit = deliver(Result.failure(error))

    internal suspend fun signIn(open: () -> Unit): Credentials {
        unclaimed.tryReceive()
        val result = CompletableDeferred<Result<Credentials>>(currentCoroutineContext().job)
        waiting = result
        try {
            open()
            return result.await().getOrThrow()
        } finally {
            result.cancel()
            if (waiting === result) waiting = null
        }
    }

    internal suspend fun restored(): Credentials = unclaimed.receive().getOrThrow()

    private fun deliver(result: Result<Credentials>) {
        if (waiting?.complete(result) != true) unclaimed.trySend(result)
    }
}

private object IgnoredLogout : Callback<Void?, AuthenticationException> {
    override fun onSuccess(result: Void?): Unit = Unit

    override fun onFailure(error: AuthenticationException): Unit = Unit
}
