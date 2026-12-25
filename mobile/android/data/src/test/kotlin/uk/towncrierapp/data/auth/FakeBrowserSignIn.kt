package uk.towncrierapp.data.auth

import com.auth0.android.result.Credentials
import kotlinx.coroutines.channels.Channel
import uk.towncrierapp.domain.auth.AuthScreen

internal class FakeBrowserSignIn(
    private val credentials: Credentials,
) : BrowserSignIn {
    val signInCalls = mutableListOf<AuthScreen>()
    val restoredResults = Channel<Result<Credentials>>(Channel.UNLIMITED)

    override suspend fun signIn(screen: AuthScreen): Credentials {
        signInCalls += screen
        return credentials
    }

    override suspend fun restored(): Credentials = restoredResults.receive().getOrThrow()
}
