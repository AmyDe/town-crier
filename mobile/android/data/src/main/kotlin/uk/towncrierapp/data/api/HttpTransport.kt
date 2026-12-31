package uk.towncrierapp.data.api

import okhttp3.Request
import okhttp3.Response

/** A thin suspend wrapper around OkHttp's `Call.Factory`. */
public interface HttpTransport {
    public suspend fun execute(request: Request): Response
}
