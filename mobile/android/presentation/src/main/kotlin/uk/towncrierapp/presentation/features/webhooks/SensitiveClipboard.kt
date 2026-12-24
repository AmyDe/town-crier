package uk.towncrierapp.presentation.features.webhooks

import uk.towncrierapp.domain.webhooks.SigningSecret

/** Puts a secret on the clipboard, marked so that the system does not preview it. */
public fun interface SensitiveClipboard {
    public fun copy(secret: SigningSecret)
}
