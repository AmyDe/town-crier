package uk.towncrierapp.presentation.sharing

import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow

/**
 * Holds an inbound App Link and hands it out exactly once. Signed in, every link is surfaced through [readyLink].
 * Signed out, a share link is offered through [signedOutLink], because its page is public. Any other link is held
 * until [onAuthenticationChanged] reports `true`.
 */
public class PendingLinkHolder {
    private var isAuthenticated = false
    private var heldLink: DeepLink? = null

    private val _readyLink = MutableStateFlow<DeepLink?>(null)
    public val readyLink: StateFlow<DeepLink?> = _readyLink.asStateFlow()

    private val _signedOutLink = MutableStateFlow<DeepLink.ShareApplication?>(null)
    public val signedOutLink: StateFlow<DeepLink.ShareApplication?> = _signedOutLink.asStateFlow()

    /** Called when a new App Link arrives - cold start (`MainActivity.onCreate`) or a running-instance re-delivery (`onNewIntent`). */
    public fun linkReceived(link: DeepLink) {
        if (isAuthenticated) {
            _readyLink.value = link
        } else {
            heldLink = link
            _signedOutLink.value = link as? DeepLink.ShareApplication
        }
    }

    /**
     * Called on every auth-state transition; dispatches a held link the moment sign-in completes. Signing out
     * drops any link the account had not consumed.
     */
    public fun onAuthenticationChanged(authenticated: Boolean) {
        if (isAuthenticated && !authenticated) {
            heldLink = null
            _readyLink.value = null
        }
        isAuthenticated = authenticated
        if (authenticated) {
            _signedOutLink.value = null
            heldLink?.let {
                _readyLink.value = it
                heldLink = null
            }
        }
    }

    /** Clears the ready link once the caller has dispatched it - a link is delivered exactly once. */
    public fun consume() {
        _readyLink.value = null
    }

    /** Clears [signedOutLink] once the caller has opened it, so that signing in does not open it again. */
    public fun consumeSignedOut() {
        if (heldLink == _signedOutLink.value) heldLink = null
        _signedOutLink.value = null
    }
}
