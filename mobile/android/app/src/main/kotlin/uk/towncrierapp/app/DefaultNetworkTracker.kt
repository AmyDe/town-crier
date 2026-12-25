package uk.towncrierapp.app

import uk.towncrierapp.data.api.DefaultNetworkListener

/** Turns the platform's per-network callbacks into what happened to the default network. */
internal class DefaultNetworkTracker<N : Any>(
    private val listener: DefaultNetworkListener,
) {
    private var default: N? = null

    fun available(network: N) {
        default = network
        listener.onDefaultNetworkChanged()
    }

    // A late loss of a replaced network must not cancel calls on the one that works.
    fun lost(network: N) {
        if (network != default) return
        default = null
        listener.onDefaultNetworkLost()
    }
}
