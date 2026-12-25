package uk.towncrierapp.presentation.sharing

import java.security.SecureRandom

/**
 * The short random code a shared link carries as `?s=<code>`. It is derived from nothing about the device or
 * user; never store it or send it at share time.
 */
public object ShareLinkCode {
    private const val LENGTH = 6
    private val alphabet = ('A'..'Z') + ('a'..'z') + ('0'..'9')
    private val random = SecureRandom()

    /** Whether [code] has the shape [generate] gives: six ASCII letters or digits. */
    public fun isWellFormed(code: String): Boolean = code.length == LENGTH && code.all { it in alphabet }

    public fun generate(): String = String(CharArray(LENGTH) { alphabet[random.nextInt(alphabet.size)] })
}
