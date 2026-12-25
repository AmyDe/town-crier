package uk.towncrierapp.data.api

import okhttp3.Call
import okhttp3.OkHttpClient
import okhttp3.Request

public class NetworkAwareCallFactory(
    private val client: OkHttpClient,
) : Call.Factory {
    override fun newCall(request: Request): Call = client.newCall(request)

    public fun onDefaultNetworkChanged() {
    }

    public fun onDefaultNetworkLost() {
    }
}
