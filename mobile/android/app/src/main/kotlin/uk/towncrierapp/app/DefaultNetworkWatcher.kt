package uk.towncrierapp.app

import android.content.Context
import android.net.ConnectivityManager
import android.net.Network
import uk.towncrierapp.data.api.DefaultNetworkListener

/** Reports default network changes to [listener] for the life of the process. */
internal fun Context.watchDefaultNetwork(listener: DefaultNetworkListener) {
    val tracker = DefaultNetworkTracker<Network>(listener)
    getSystemService(ConnectivityManager::class.java).registerDefaultNetworkCallback(
        object : ConnectivityManager.NetworkCallback() {
            override fun onAvailable(network: Network) = tracker.available(network)

            override fun onLost(network: Network) = tracker.lost(network)
        },
    )
}
