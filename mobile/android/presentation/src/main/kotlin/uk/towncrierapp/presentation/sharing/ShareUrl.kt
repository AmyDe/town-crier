package uk.towncrierapp.presentation.sharing

/**
 * Builds the canonical public share URL for a planning application:
 * `https://share.towncrierapp.uk/a/{authoritySlug}/{ref}`.
 *
 * [ref] is the application's full area-prefixed PlanIt name, verbatim; its
 * slashes are preserved as path separators. [authoritySlug] always comes from
 * the API; this object never computes one.
 */
public object ShareUrl {
    /** Origin of the public share surface. Mirrors the web `SHARE_ORIGIN` constant and iOS `ShareURL.origin`. */
    public const val ORIGIN: String = "https://share.towncrierapp.uk"

    /**
     * Returns the canonical share URL, or `null` when either component is
     * empty. Only unsafe characters in [ref] are percent-encoded —
     * [encodePathAllowed] keeps `/`, so the ref's slashes remain path
     * separators. [authoritySlug] is already URL-safe (API-emitted slug).
     * A non-null [linkCode] is appended as `?s=<code>`.
     */
    public fun build(
        authoritySlug: String,
        ref: String,
        linkCode: String? = null,
    ): String? {
        if (authoritySlug.isEmpty() || ref.isEmpty()) return null
        val url = "$ORIGIN/a/$authoritySlug/${encodePathAllowed(ref)}"
        return if (linkCode == null) url else "$url?s=$linkCode"
    }
}

// Equivalent of iOS `CharacterSet.urlPathAllowed`, keeping "/" so `ref` slashes
// survive. Hand-rolled because `android.net.Uri` is unusable in plain JVM tests.
private val PATH_ALLOWED_CHARS: Set<Char> =
    (('A'..'Z') + ('a'..'z') + ('0'..'9') + "-._~!$&'()*+,;=:@/".toList()).toSet()

private fun encodePathAllowed(value: String): String =
    buildString {
        for (byte in value.toByteArray(Charsets.UTF_8)) {
            val char = byte.toInt().toChar()
            if (byte >= 0 && char in PATH_ALLOWED_CHARS) {
                append(char)
            } else {
                append('%')
                append("%02X".format(byte.toInt() and 0xFF))
            }
        }
    }
