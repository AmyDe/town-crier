package uk.towncrierapp.data.api

import okhttp3.Call
import okhttp3.ConnectionPool
import okhttp3.OkHttpClient
import okhttp3.Request

/**
 * Sends calls through [client] and stops reusing its connections when the device's default network moves.
 * A connection whose network has gone stays open and silent, so a request on it only ends at the read timeout.
 */
public class NetworkAwareCallFactory(
    private val client: OkHttpClient,
) : Call.Factory,
    DefaultNetworkListener {
    @Volatile
    private var current = client

    override fun newCall(request: Request): Call = current.newCall(request)

    override fun onDefaultNetworkChanged() {
        dropConnections()
    }

    override fun onDefaultNetworkLost() {
        dropConnections()
        current.dispatcher.cancelAll()
    }

    // A new pool, not only evictAll(): eviction skips a connection that still has a request on it.
    private fun dropConnections() {
        val old = current
        current = client.newBuilder().connectionPool(ConnectionPool()).build()
        old.connectionPool.evictAll()
    }
}
