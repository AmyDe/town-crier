package uk.towncrierapp.presentation.sharing

import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow

/**
 * Holds an inbound App Link until [onAuthenticationChanged] reports `true`,
 * then surfaces it exactly once via [readyLink] for the caller to dispatch and
 * [consume]. A link tapped while signed out must not trigger a fetch: the app
 * has no signed-out detail view.
 */
public class PendingLinkHolder {
    private var isAuthenticated = false
    private var heldLink: DeepLink? = null

    private val _readyLink = MutableStateFlow<DeepLink?>(null)
    public val readyLink: StateFlow<DeepLink?> = _readyLink.asStateFlow()

    /** Called when a new App Link arrives - cold start (`MainActivity.onCreate`) or a running-instance re-delivery (`onNewIntent`). */
    public fun linkReceived(link: DeepLink) {
        if (isAuthenticated) {
            _readyLink.value = link
        } else {
            heldLink = link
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
}
