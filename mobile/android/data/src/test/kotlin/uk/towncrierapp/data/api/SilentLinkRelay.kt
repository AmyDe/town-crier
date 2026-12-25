package uk.towncrierapp.data.api

import java.io.IOException
import java.net.InetAddress
import java.net.ServerSocket
import java.net.Socket
import java.util.concurrent.CopyOnWriteArrayList
import kotlin.concurrent.thread

/** A TCP relay to [targetPort] that can stop carrying bytes on its open connections without closing them. */
internal class SilentLinkRelay(
    private val targetPort: Int,
) : AutoCloseable {
    private class Link(
        val client: Socket,
        val server: Socket,
    ) {
        @Volatile
        var silent = false
    }

    private val listener = ServerSocket(0, 50, InetAddress.getLoopbackAddress())
    private val links = CopyOnWriteArrayList<Link>()

    val port: Int = listener.localPort

    val connections: Int get() = links.size

    init {
        thread(isDaemon = true) {
            while (!listener.isClosed) {
                try {
                    val client = listener.accept()
                    val link = Link(client, Socket(InetAddress.getLoopbackAddress(), targetPort))
                    links += link
                    pump(link, link.client, link.server)
                    pump(link, link.server, link.client)
                } catch (_: IOException) {
                    // Closed.
                }
            }
        }
    }

    /** Silences the connections open now. Later connections work, as they do on a network that came back. */
    fun goSilent() {
        links.forEach { it.silent = true }
    }

    private fun pump(
        link: Link,
        from: Socket,
        to: Socket,
    ) {
        thread(isDaemon = true) {
            try {
                val buffer = ByteArray(16 * 1024)
                while (true) {
                    val read = from.getInputStream().read(buffer)
                    if (read < 0) break
                    if (!link.silent) to.getOutputStream().write(buffer, 0, read)
                }
                if (!link.silent) to.close()
            } catch (_: IOException) {
                // Either side closed.
            }
        }
    }

    override fun close() {
        listener.close()
        links.forEach {
            it.client.close()
            it.server.close()
        }
    }
}
